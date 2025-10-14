package rules

import (
	"fmt"
	"log"
	"slices"
	"strings"
	"time"

	"github.com/kaffeed/rankforge/internal/api"
	"github.com/kaffeed/rankforge/internal/config"
)

type EligibilityResult struct {
	Member       api.Membership
	Eligible     bool
	CurrentRank  string
	NextRank     string
	Reasons      []string
	ActivityData map[string]any
}

type Engine struct {
	config    *config.Config
	apiClient *api.Client
}

func NewEngine(cfg *config.Config, client *api.Client) *Engine {
	return &Engine{
		config:    cfg,
		apiClient: client,
	}
}

func (e *Engine) EvaluateEligibility(members []api.Membership) ([]EligibilityResult, error) {
	var results []EligibilityResult

	// Determine the period to use based on the longest rankup cooldown needed
	// Since we're checking "since last rankup", we need to use a period that covers that time
	// For simplicity, we'll use "month" as it's a common period
	// TODO: Make this configurable or calculate based on max cooldown in criteria
	period := "month"

	// Fetch bulk gains data for all members at once to avoid rate limiting
	groupID := e.config.GroupID
	groupGains, err := e.apiClient.GetGroupGains(groupID, period)
	if err != nil {
		log.Printf("Warning: Could not fetch group gains: %v", err)
		// Continue with empty gains data - members will be marked as inactive
		groupGains = []api.GroupGainEntry{}
	}

	// Build lookup map for efficient access: username -> gains data
	gainsLookup := make(map[string]*api.GroupGainEntry)
	for i := range groupGains {
		// Use username (lowercase) as key for case-insensitive lookup
		key := strings.ToLower(groupGains[i].Player.Username)
		gainsLookup[key] = &groupGains[i]
	}

	log.Printf("Fetched gains data for %d members from group API", len(gainsLookup))

	for _, member := range members {
		result := e.evaluateMember(member, gainsLookup, period)
		results = append(results, result)
	}

	return results, nil
}

func (e *Engine) evaluateMember(member api.Membership, gainsLookup map[string]*api.GroupGainEntry, period string) EligibilityResult {
	result := EligibilityResult{
		Member:       member,
		Eligible:     true,
		CurrentRank:  member.Role,
		Reasons:      []string{},
		ActivityData: make(map[string]any),
	}

	// Check if role is excluded
	if e.config.IsRoleExcluded(member.Role) {
		result.Eligible = false
		result.Reasons = append(result.Reasons, fmt.Sprintf("Role '%s' is excluded from promotions", member.Role))
		return result
	}

	// Check if already at or above max rank
	if e.config.IsAtOrAboveMaxRank(member.Role) {
		result.Eligible = false
		result.Reasons = append(result.Reasons, fmt.Sprintf("Already at or above max rank '%s'", e.config.PromotionRules.MaxRank))
		return result
	}

	// Get next rank in hierarchy
	nextRank, hasNext := e.config.GetNextRank(member.Role)
	if !hasNext {
		result.Eligible = false
		result.Reasons = append(result.Reasons, fmt.Sprintf("No higher rank available for '%s'", member.Role))
		return result
	}
	result.NextRank = nextRank

	// Get promotion criteria for the target rank
	criteria := e.config.GetCriteriaForRank(nextRank)

	// Check time since last rankup
	timeSinceRankupResult := e.checkTimeSinceLastRankup(member, criteria)
	result.ActivityData["time_since_rankup"] = timeSinceRankupResult

	if !timeSinceRankupResult["meets_cooldown"].(bool) {
		result.Eligible = false
		result.Reasons = append(result.Reasons,
			fmt.Sprintf("Only %d days since last rank change, need %d days",
				timeSinceRankupResult["days_since_rankup"].(int),
				criteria.MinDaysSinceLastRankup))
		return result
	}

	// Check activity since last rankup (XP and bosses)
	activityResult := e.checkActivitySinceLastRankup(member, gainsLookup, criteria, period)
	// Merge activity data
	for key, value := range activityResult {
		result.ActivityData[key] = value
	}

	if !activityResult["has_activity"].(bool) {
		result.Eligible = false
		if err, hasErr := activityResult["error"]; hasErr && err != nil {
			result.Reasons = append(result.Reasons, fmt.Sprintf("Could not verify activity: %s", err))
		} else {
			// Build detailed reason based on criteria
			if criteria.ActivityLogic == "AND" {
				result.Reasons = append(result.Reasons,
					fmt.Sprintf("Need %d XP AND %d boss kills (gained %d XP, %d bosses)",
						criteria.MinXPSinceLastRankup,
						criteria.MinBossesKilledSinceLastRankup,
						activityResult["xp_gained"].(int64),
						activityResult["bosses_killed"].(int)))
			} else {
				result.Reasons = append(result.Reasons,
					fmt.Sprintf("Need %d XP OR %d boss kills (gained %d XP, %d bosses)",
						criteria.MinXPSinceLastRankup,
						criteria.MinBossesKilledSinceLastRankup,
						activityResult["xp_gained"].(int64),
						activityResult["bosses_killed"].(int)))
			}
		}
	}

	return result
}

func (e *Engine) checkTimeSinceLastRankup(member api.Membership, criteria config.PromotionCriteria) map[string]any {
	result := map[string]any{
		"last_rankup":       member.UpdatedAt,
		"days_since_rankup": 0,
		"required_days":     criteria.MinDaysSinceLastRankup,
		"meets_cooldown":    false,
	}

	daysSince := int(time.Since(member.UpdatedAt).Hours() / 24)
	result["days_since_rankup"] = daysSince
	result["meets_cooldown"] = daysSince >= criteria.MinDaysSinceLastRankup

	return result
}

func (e *Engine) checkActivitySinceLastRankup(member api.Membership, gainsLookup map[string]*api.GroupGainEntry, criteria config.PromotionCriteria, period string) map[string]any {
	result := map[string]any{
		"xp_gained":     int64(0),
		"bosses_killed": 0,
		"meets_xp":      false,
		"meets_bosses":  false,
		"has_activity":  false,
		"error":         nil,
	}

	// Look up gains data from bulk response
	key := strings.ToLower(member.Player.Username)
	gainEntry, found := gainsLookup[key]
	if !found {
		// Member not found in gains data - likely inactive
		result["error"] = "Member not found in group gains data"
		return result
	}

	// Get XP gained
	xpGained := gainEntry.Data.Gained
	result["xp_gained"] = xpGained

	// Get boss kills - fetch individual player gains if boss tracking is required
	bossesKilled := 0
	if criteria.MinBossesKilledSinceLastRankup > 0 {
		// Only fetch boss data if it's actually required by the criteria
		playerGains, err := e.apiClient.GetPlayerGains(member.Player.Username, period)
		if err != nil {
			log.Printf("Warning: Could not fetch boss data for %s: %v", member.Player.Username, err)
			// Continue without boss data - will fail boss requirement if AND logic
		} else {
			bossesKilled = api.GetTotalBossKills(playerGains)
		}
	}
	result["bosses_killed"] = bossesKilled

	// Check if criteria are met
	meetsXP := xpGained >= criteria.MinXPSinceLastRankup
	meetsBosses := bossesKilled >= criteria.MinBossesKilledSinceLastRankup

	result["meets_xp"] = meetsXP
	result["meets_bosses"] = meetsBosses

	// Apply activity logic
	if criteria.ActivityLogic == "AND" {
		result["has_activity"] = meetsXP && meetsBosses
	} else { // "OR"
		result["has_activity"] = meetsXP || meetsBosses
	}

	return result
}

func (e *Engine) GetEligibleMembers(results []EligibilityResult) []EligibilityResult {
	return slices.DeleteFunc(results, func(r EligibilityResult) bool { return !r.Eligible })
}
