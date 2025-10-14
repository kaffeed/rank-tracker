package config

import (
	"fmt"
	"io/ioutil"
	"strings"

	"gopkg.in/yaml.v3"
)

type Config struct {
	GroupID        int             `yaml:"group_id"`
	DiscordWebhook string          `yaml:"discord_webhook"`
	Ranks          map[string]Rank `yaml:"ranks"`
	PromotionRules PromotionRules  `yaml:"promotion_rules"`
}

type Rank struct {
	Predecessors      []string           `yaml:"predecessors"`
	PromotionCriteria *PromotionCriteria `yaml:"promotion_criteria,omitempty"`
}

type PromotionRules struct {
	ExcludeRoles    []string          `yaml:"exclude_roles"`
	MaxRank         string            `yaml:"max_rank"`
	DefaultCriteria PromotionCriteria `yaml:"default_criteria"`
}

type PromotionCriteria struct {
	MinDaysSinceLastRankup         int    `yaml:"min_days_since_last_rankup"`
	MinXPSinceLastRankup           int64  `yaml:"min_xp_since_last_rankup"`
	MinBossesKilledSinceLastRankup int    `yaml:"min_bosses_killed_since_last_rankup"`
	ActivityLogic                  string `yaml:"activity_logic"` // "OR" or "AND"
}

func LoadConfig(filename string) (*Config, error) {
	data, err := ioutil.ReadFile(filename)
	if err != nil {
		return nil, fmt.Errorf("failed to read config file: %w", err)
	}

	var config Config
	if err := yaml.Unmarshal(data, &config); err != nil {
		return nil, fmt.Errorf("failed to parse config file: %w", err)
	}

	if err := config.Validate(); err != nil {
		return nil, fmt.Errorf("invalid configuration: %w", err)
	}

	return &config, nil
}

func (c *Config) Validate() error {
	if c.GroupID <= 0 {
		return fmt.Errorf("group_id must be a positive integer")
	}

	if c.DiscordWebhook == "" {
		return fmt.Errorf("discord_webhook is required")
	}

	if len(c.Ranks) == 0 {
		return fmt.Errorf("ranks cannot be empty")
	}

	if c.PromotionRules.MaxRank == "" {
		return fmt.Errorf("promotion_rules.max_rank is required")
	}

	// Validate max_rank exists in ranks
	if _, exists := c.Ranks[c.PromotionRules.MaxRank]; !exists {
		return fmt.Errorf("promotion_rules.max_rank '%s' not found in ranks", c.PromotionRules.MaxRank)
	}

	// Validate default criteria
	if err := c.validateCriteria(&c.PromotionRules.DefaultCriteria, "default_criteria"); err != nil {
		return err
	}

	// Validate each rank's predecessors and criteria
	for rankName, rank := range c.Ranks {
		// Validate predecessors exist
		for _, pred := range rank.Predecessors {
			if _, exists := c.Ranks[pred]; !exists {
				return fmt.Errorf("rank '%s' has invalid predecessor '%s'", rankName, pred)
			}
		}

		// Validate rank-specific criteria if provided
		if rank.PromotionCriteria != nil {
			if err := c.validateCriteria(rank.PromotionCriteria, fmt.Sprintf("rank '%s' criteria", rankName)); err != nil {
				return err
			}
		}
	}

	// Validate rank graph
	if err := c.ValidateRankGraph(); err != nil {
		return fmt.Errorf("invalid rank graph: %w", err)
	}

	return nil
}

func (c *Config) validateCriteria(criteria *PromotionCriteria, context string) error {
	if criteria.MinDaysSinceLastRankup < 0 {
		return fmt.Errorf("%s: min_days_since_last_rankup must be non-negative", context)
	}

	if criteria.MinXPSinceLastRankup < 0 {
		return fmt.Errorf("%s: min_xp_since_last_rankup must be non-negative", context)
	}

	if criteria.MinBossesKilledSinceLastRankup < 0 {
		return fmt.Errorf("%s: min_bosses_killed_since_last_rankup must be non-negative", context)
	}

	if criteria.ActivityLogic != "OR" && criteria.ActivityLogic != "AND" {
		return fmt.Errorf("%s: activity_logic must be 'OR' or 'AND'", context)
	}

	return nil
}

// ValidateRankGraph checks for cycles and ensures all ranks are reachable
func (c *Config) ValidateRankGraph() error {
	// Find entry-level ranks (no predecessors)
	entryRanks := []string{}
	for rankName, rank := range c.Ranks {
		if len(rank.Predecessors) == 0 {
			entryRanks = append(entryRanks, rankName)
		}
	}

	if len(entryRanks) == 0 {
		return fmt.Errorf("no entry-level ranks found (at least one rank must have no predecessors)")
	}

	// Check for cycles using DFS
	visited := make(map[string]bool)
	recStack := make(map[string]bool)

	var hasCycle func(string) bool
	hasCycle = func(rank string) bool {
		visited[rank] = true
		recStack[rank] = true

		if rankDef, exists := c.Ranks[rank]; exists {
			for _, pred := range rankDef.Predecessors {
				if !visited[pred] {
					if hasCycle(pred) {
						return true
					}
				} else if recStack[pred] {
					return true
				}
			}
		}

		recStack[rank] = false
		return false
	}

	for rankName := range c.Ranks {
		if !visited[rankName] {
			if hasCycle(rankName) {
				return fmt.Errorf("cycle detected in rank graph")
			}
		}
	}

	// Check reachability from entry ranks using BFS
	reachable := make(map[string]bool)
	queue := make([]string, len(entryRanks))
	copy(queue, entryRanks)

	for _, entry := range entryRanks {
		reachable[entry] = true
	}

	// Build successor map (reverse of predecessors)
	successors := make(map[string][]string)
	for rankName, rank := range c.Ranks {
		for _, pred := range rank.Predecessors {
			successors[pred] = append(successors[pred], rankName)
		}
	}

	// BFS to find all reachable ranks
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]

		for _, successor := range successors[current] {
			if !reachable[successor] {
				reachable[successor] = true
				queue = append(queue, successor)
			}
		}
	}

	// Check if all ranks are reachable
	for rankName := range c.Ranks {
		if !reachable[rankName] {
			return fmt.Errorf("rank '%s' is not reachable from any entry-level rank", rankName)
		}
	}

	return nil
}

// GetPredecessors returns the list of valid predecessor ranks for the given rank
func (c *Config) GetPredecessors(rank string) []string {
	if rankDef, exists := c.Ranks[rank]; exists {
		return rankDef.Predecessors
	}
	return []string{}
}

// CanPromoteFromTo checks if promotion from 'from' rank to 'to' rank is valid
func (c *Config) CanPromoteFromTo(from, to string) bool {
	if _, exists := c.Ranks[to]; !exists {
		return false
	}

	predecessors := c.GetPredecessors(to)
	for _, pred := range predecessors {
		if strings.EqualFold(pred, from) {
			return true
		}
	}
	return false
}

// GetCriteriaForRank returns the promotion criteria for a rank, merging defaults with rank-specific overrides
func (c *Config) GetCriteriaForRank(rank string) PromotionCriteria {
	// Start with defaults
	criteria := c.PromotionRules.DefaultCriteria

	// Override with rank-specific criteria if present
	if rankDef, exists := c.Ranks[rank]; exists && rankDef.PromotionCriteria != nil {
		rankCriteria := rankDef.PromotionCriteria

		// Override each field if it's set (non-zero/non-empty)
		if rankCriteria.MinDaysSinceLastRankup > 0 {
			criteria.MinDaysSinceLastRankup = rankCriteria.MinDaysSinceLastRankup
		}
		if rankCriteria.MinXPSinceLastRankup > 0 {
			criteria.MinXPSinceLastRankup = rankCriteria.MinXPSinceLastRankup
		}
		if rankCriteria.MinBossesKilledSinceLastRankup > 0 {
			criteria.MinBossesKilledSinceLastRankup = rankCriteria.MinBossesKilledSinceLastRankup
		}
		if rankCriteria.ActivityLogic != "" {
			criteria.ActivityLogic = rankCriteria.ActivityLogic
		}
	}

	return criteria
}

// IsRoleExcluded checks if a role is excluded from promotions
func (c *Config) IsRoleExcluded(role string) bool {
	for _, excludedRole := range c.PromotionRules.ExcludeRoles {
		if strings.EqualFold(role, excludedRole) {
			return true
		}
	}
	return false
}

// IsAtOrAboveMaxRank checks if the current role is at or above the maximum promotable rank
func (c *Config) IsAtOrAboveMaxRank(currentRole string) bool {
	// Build rank levels using BFS from entry ranks
	rankLevels := c.buildRankLevels()

	currentLevel, currentExists := rankLevels[strings.ToLower(currentRole)]
	maxLevel, maxExists := rankLevels[strings.ToLower(c.PromotionRules.MaxRank)]

	if !currentExists || !maxExists {
		return true // If we can't determine, assume at or above max
	}

	return currentLevel >= maxLevel
}

// buildRankLevels assigns a level to each rank based on distance from entry ranks
func (c *Config) buildRankLevels() map[string]int {
	levels := make(map[string]int)

	// Find entry ranks and set them to level 0
	queue := []string{}
	for rankName, rank := range c.Ranks {
		if len(rank.Predecessors) == 0 {
			levels[strings.ToLower(rankName)] = 0
			queue = append(queue, rankName)
		}
	}

	// Build successor map
	successors := make(map[string][]string)
	for rankName, rank := range c.Ranks {
		for _, pred := range rank.Predecessors {
			successors[strings.ToLower(pred)] = append(successors[strings.ToLower(pred)], rankName)
		}
	}

	// BFS to assign levels
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		currentLevel := levels[strings.ToLower(current)]

		for _, successor := range successors[strings.ToLower(current)] {
			successorKey := strings.ToLower(successor)
			if existingLevel, exists := levels[successorKey]; !exists || currentLevel+1 < existingLevel {
				levels[successorKey] = currentLevel + 1
				queue = append(queue, successor)
			}
		}
	}

	return levels
}

// GetNextRank returns the next rank in the hierarchy (first valid successor)
func (c *Config) GetNextRank(currentRank string) (string, bool) {
	// Find all ranks that have currentRank as a predecessor
	for rankName, rank := range c.Ranks {
		for _, pred := range rank.Predecessors {
			if strings.EqualFold(pred, currentRank) {
				return rankName, true
			}
		}
	}
	return "", false
}
