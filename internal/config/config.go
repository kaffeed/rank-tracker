package config

import (
	"fmt"
	"io/ioutil"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

type Config struct {
	GroupID         int              `yaml:"group_id"`
	DiscordWebhook  string           `yaml:"discord_webhook"`
	RankHierarchy   []string         `yaml:"rank_hierarchy"`
	PromotionRules  PromotionRules   `yaml:"promotion_rules"`
	RankChangeRules *RankChangeRules `yaml:"rank_change_rules,omitempty"`
}

type PromotionRules struct {
	ExcludeRoles   []string `yaml:"exclude_roles"`
	MaxRank        string   `yaml:"max_rank"`
	ActivityPeriod string   `yaml:"activity_period"`
}

type RankChangeRules struct {
	CooldownDays     int  `yaml:"cooldown_days"`
	EnforceCooldown  bool `yaml:"enforce_cooldown"`
	AllowWhenUnknown bool `yaml:"allow_when_unknown"`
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

	if len(c.RankHierarchy) == 0 {
		return fmt.Errorf("rank_hierarchy cannot be empty")
	}

	if c.PromotionRules.MaxRank == "" {
		return fmt.Errorf("promotion_rules.max_rank is required")
	}

	// Validate max_rank exists in hierarchy
	maxRankFound := false
	for _, rank := range c.RankHierarchy {
		if strings.EqualFold(rank, c.PromotionRules.MaxRank) {
			maxRankFound = true
			break
		}
	}
	if !maxRankFound {
		return fmt.Errorf("promotion_rules.max_rank '%s' not found in rank_hierarchy", c.PromotionRules.MaxRank)
	}

	validPeriods := []string{"day", "week", "month", "year"}
	validPeriod := false
	for _, period := range validPeriods {
		if c.PromotionRules.ActivityPeriod == period {
			validPeriod = true
			break
		}
	}
	if !validPeriod {
		return fmt.Errorf("promotion_rules.activity_period must be one of: %v", validPeriods)
	}

	// Validate rank change rules (optional section)
	if c.RankChangeRules != nil {
		if c.RankChangeRules.CooldownDays < 0 {
			return fmt.Errorf("rank_change_rules.cooldown_days must be non-negative")
		}
	}

	return nil
}

func (c *Config) GetActivityPeriod() time.Duration {
	switch c.PromotionRules.ActivityPeriod {
	case "day":
		return 24 * time.Hour
	case "week":
		return 7 * 24 * time.Hour
	case "month":
		return 30 * 24 * time.Hour
	case "year":
		return 365 * 24 * time.Hour
	default:
		return 30 * 24 * time.Hour
	}
}

func (c *Config) GetRankIndex(rank string) int {
	for i, r := range c.RankHierarchy {
		if strings.EqualFold(r, rank) {
			return i
		}
	}
	return -1
}

func (c *Config) GetNextRank(currentRank string) (string, bool) {
	currentIndex := c.GetRankIndex(currentRank)
	if currentIndex == -1 || currentIndex >= len(c.RankHierarchy)-1 {
		return "", false
	}
	return c.RankHierarchy[currentIndex+1], true
}

func (c *Config) IsRoleExcluded(role string) bool {
	for _, excludedRole := range c.PromotionRules.ExcludeRoles {
		if strings.EqualFold(role, excludedRole) {
			return true
		}
	}
	return false
}

func (c *Config) IsAtOrAboveMaxRank(currentRole string) bool {
	currentIndex := c.GetRankIndex(currentRole)
	maxIndex := c.GetRankIndex(c.PromotionRules.MaxRank)

	if currentIndex == -1 || maxIndex == -1 {
		return true
	}

	return currentIndex >= maxIndex
}

// Helper methods for rank change rules
func (c *Config) IsRankChangeCooldownEnabled() bool {
	return c.RankChangeRules != nil && c.RankChangeRules.EnforceCooldown
}

func (c *Config) GetRankChangeCooldownDays() int {
	if c.RankChangeRules == nil {
		return 0
	}
	return c.RankChangeRules.CooldownDays
}

func (c *Config) ShouldAllowWhenRankHistoryUnknown() bool {
	if c.RankChangeRules == nil {
		return true // Default to allowing when unknown
	}
	return c.RankChangeRules.AllowWhenUnknown
}