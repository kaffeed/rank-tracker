package rules

import (
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/kaffeed/rank-tracker/internal/api"
	"github.com/kaffeed/rank-tracker/internal/config"
)

type EligibilityResult struct {
	Member        api.Membership
	Eligible      bool
	CurrentRank   string
	NextRank      string
	Reasons       []string
	ActivityData  map[string]interface{}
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

	// Fetch bulk gains data for all members at once to avoid rate limiting
	groupID := e.config.GroupID
	groupGains, err := e.apiClient.GetGroupGains(groupID, e.config.PromotionRules.ActivityPeriod)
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
		result := e.evaluateMember(member, gainsLookup)
		results = append(results, result)
	}

	return results, nil
}

func (e *Engine) evaluateMember(member api.Membership, gainsLookup map[string]*api.GroupGainEntry) EligibilityResult {
	result := EligibilityResult{
		Member:       member,
		Eligible:     true,
		CurrentRank:  member.Role,
		Reasons:      []string{},
		ActivityData: make(map[string]interface{}),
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

	// Check clan tenure - must be in clan longer than activity period
	tenureResult := e.checkClanTenure(member)
	result.ActivityData["tenure_info"] = tenureResult

	if !tenureResult["meets_tenure_requirement"].(bool) {
		result.Eligible = false
		result.Reasons = append(result.Reasons,
			fmt.Sprintf("Only %d days in clan, need at least %d days for %s activity period",
				tenureResult["days_in_clan"].(int),
				tenureResult["required_days"].(int),
				e.config.PromotionRules.ActivityPeriod))
		return result
	}

	// Check rank change history - enforce cooldown period if enabled
	if e.config.IsRankChangeCooldownEnabled() {
		rankChangeResult := e.checkRankChangeHistory(member)
		result.ActivityData["rank_change_info"] = rankChangeResult

		if !rankChangeResult["eligible_for_change"].(bool) {
			result.Eligible = false
			result.Reasons = append(result.Reasons,
				fmt.Sprintf("Last rank change was %d days ago, need %d day cooldown",
					rankChangeResult["days_since_change"].(int),
					rankChangeResult["required_cooldown"].(int)))
			return result
		}
	}

	// Check recent activity - core promotion criterion
	activityResult := e.checkRecentActivity(member, gainsLookup)
	// Merge activity data with existing tenure info
	for key, value := range activityResult {
		result.ActivityData[key] = value
	}

	if !activityResult["has_activity"].(bool) {
		result.Eligible = false
		if err, hasErr := activityResult["error"]; hasErr && err != nil {
			result.Reasons = append(result.Reasons, fmt.Sprintf("Could not verify activity: %s", err))
		} else {
			result.Reasons = append(result.Reasons, fmt.Sprintf("No activity detected in the last %s", e.config.PromotionRules.ActivityPeriod))
		}
	}

	return result
}


func (e *Engine) checkRecentActivity(member api.Membership, gainsLookup map[string]*api.GroupGainEntry) map[string]interface{} {
	result := map[string]interface{}{
		"exp_gained":   int64(0),
		"has_activity": false,
		"error":       nil,
	}

	// Look up gains data from bulk response
	key := strings.ToLower(member.Player.Username)
	gainEntry, found := gainsLookup[key]
	if !found {
		// Member not found in gains data - likely inactive
		result["error"] = "Member not found in group gains data"
		return result
	}

	// Check if player has any experience gained (indicating activity)
	expGained := gainEntry.Data.Gained
	result["exp_gained"] = expGained
	// Any experience gain indicates activity
	result["has_activity"] = expGained > 0

	return result
}

func (e *Engine) checkClanTenure(member api.Membership) map[string]interface{} {
	result := map[string]interface{}{
		"days_in_clan":              0,
		"required_days":             0,
		"meets_tenure_requirement": false,
	}

	daysInClan := int(time.Since(member.CreatedAt).Hours() / 24)
	requiredDays := int(e.config.GetActivityPeriod().Hours() / 24)

	result["days_in_clan"] = daysInClan
	result["required_days"] = requiredDays
	result["meets_tenure_requirement"] = daysInClan >= requiredDays

	return result
}

func (e *Engine) checkRankChangeHistory(member api.Membership) map[string]interface{} {
	result := map[string]interface{}{
		"last_rank_change":      nil,
		"days_since_change":     0,
		"required_cooldown":     0,
		"eligible_for_change":   false,
		"history_available":     true,
	}

	requiredCooldown := e.config.GetRankChangeCooldownDays()
	result["required_cooldown"] = requiredCooldown

	// Use membership.UpdatedAt as proxy for last rank change
	// This field gets updated whenever roles are changed in WiseOldMan
	lastChange := member.UpdatedAt
	result["last_rank_change"] = lastChange

	daysSince := int(time.Since(lastChange).Hours() / 24)
	result["days_since_change"] = daysSince
	result["eligible_for_change"] = daysSince >= requiredCooldown

	return result
}

func (e *Engine) GetEligibleMembers(results []EligibilityResult) []EligibilityResult {
	var eligible []EligibilityResult

	for _, result := range results {
		if result.Eligible {
			eligible = append(eligible, result)
		}
	}

	return eligible
}