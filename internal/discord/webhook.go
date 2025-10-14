package discord

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/kaffeed/rankforge/internal/rules"
)

type WebhookMessage struct {
	Content string  `json:"content,omitempty"`
	Embeds  []Embed `json:"embeds,omitempty"`
}

type Embed struct {
	Title       string    `json:"title,omitempty"`
	Description string    `json:"description,omitempty"`
	Color       int       `json:"color,omitempty"`
	Timestamp   time.Time `json:"timestamp,omitempty"`
	Fields      []Field   `json:"fields,omitempty"`
}

type Field struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Inline bool   `json:"inline,omitempty"`
}

type Client struct {
	webhookURL string
	httpClient *http.Client
}

func NewClient(webhookURL string) *Client {
	return &Client{
		webhookURL: webhookURL,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

func (c *Client) SendRankUpReport(groupName string, eligible []rules.EligibilityResult, totalMembers int) error {
	// Send summary embed first
	if err := c.sendSummaryEmbed(groupName, eligible, totalMembers); err != nil {
		return fmt.Errorf("failed to send summary embed: %w", err)
	}

	// Send members list if any eligible
	if len(eligible) > 0 {
		if err := c.sendMembersList(eligible); err != nil {
			return fmt.Errorf("failed to send members list: %w", err)
		}
	}

	return nil
}

func (c *Client) sendSummaryEmbed(groupName string, eligible []rules.EligibilityResult, totalMembers int) error {
	embed := c.buildSummaryEmbed(groupName, eligible, totalMembers)
	message := WebhookMessage{
		Embeds: []Embed{embed},
	}
	return c.sendMessage(message)
}

func (c *Client) sendMembersList(eligible []rules.EligibilityResult) error {
	memberText := c.buildMembersTextMessage(eligible)
	message := WebhookMessage{
		Content: memberText,
	}
	return c.sendMessage(message)
}

func (c *Client) buildSummaryEmbed(groupName string, eligible []rules.EligibilityResult, totalMembers int) Embed {
	if len(eligible) == 0 {
		return Embed{
			Title:       fmt.Sprintf("📊 Rank-Up Summary - %s", groupName),
			Description: fmt.Sprintf("No members are currently eligible for rank-up out of %d total members", totalMembers),
			Color:       0xffa500, // Orange color
			Timestamp:   time.Now(),
		}
	}

	// Calculate statistics
	var totalExp, totalRecentGains int64
	var totalBossKills int
	var membersWithRankupInfo int
	var totalDaysSinceRankup int

	for _, result := range eligible {
		totalExp += result.Member.Player.Exp
		if expGained, ok := result.ActivityData["xp_gained"].(int64); ok {
			totalRecentGains += expGained
		}
		if bossesKilled, ok := result.ActivityData["bosses_killed"].(int); ok {
			totalBossKills += bossesKilled
		}
		if timeSinceRankup, ok := result.ActivityData["time_since_rankup"].(map[string]interface{}); ok {
			if daysSince, ok := timeSinceRankup["days_since_rankup"].(int); ok {
				totalDaysSinceRankup += daysSince
				membersWithRankupInfo++
			}
		}
	}

	avgDaysSinceRankup := 0
	if membersWithRankupInfo > 0 {
		avgDaysSinceRankup = totalDaysSinceRankup / membersWithRankupInfo
	}

	statisticsValue := fmt.Sprintf(
		"Total XP: %s\nRecent gains: %s\nBoss kills: %d",
		formatExperience(totalExp),
		formatExperience(totalRecentGains),
		totalBossKills,
	)

	if avgDaysSinceRankup > 0 {
		statisticsValue += fmt.Sprintf("\nAvg days since rankup: %d", avgDaysSinceRankup)
	}

	return Embed{
		Title:       fmt.Sprintf("📊 Rank-Up Summary - %s", groupName),
		Description: fmt.Sprintf("Found **%d** eligible members out of %d total members", len(eligible), totalMembers),
		Color:       0x00ff00, // Green color
		Timestamp:   time.Now(),
		Fields: []Field{
			{
				Name:   "Statistics",
				Value:  statisticsValue,
				Inline: true,
			},
		},
	}
}

func (c *Client) buildMembersTextMessage(eligible []rules.EligibilityResult) string {
	if len(eligible) == 0 {
		return ""
	}

	memberText := "**Eligible Members for Rank-Up:**\n\n"

	for i, result := range eligible {
		line := fmt.Sprintf("%d. **%s** (%s → %s)",
			i+1,
			result.Member.Player.DisplayName,
			result.CurrentRank,
			result.NextRank,
		)

		// Add time since last rankup if available
		if timeSinceRankup, ok := result.ActivityData["time_since_rankup"].(map[string]interface{}); ok {
			if daysSince, ok := timeSinceRankup["days_since_rankup"].(int); ok {
				line += fmt.Sprintf(" | %dd since promo", daysSince)
			}
		}

		// Add XP gained if available
		if xpGained, ok := result.ActivityData["xp_gained"].(int64); ok && xpGained > 0 {
			line += fmt.Sprintf(" | %s XP", formatExperience(xpGained))
		}

		// Add boss kills if available and > 0
		if bossesKilled, ok := result.ActivityData["bosses_killed"].(int); ok && bossesKilled > 0 {
			line += fmt.Sprintf(" | %d bosses", bossesKilled)
		}

		memberText += line + "\n"
	}

	return memberText
}

func (c *Client) sendMessage(message WebhookMessage) error {
	jsonData, err := json.Marshal(message)
	if err != nil {
		return fmt.Errorf("failed to marshal webhook message: %w", err)
	}

	resp, err := c.httpClient.Post(c.webhookURL, "application/json", bytes.NewBuffer(jsonData))
	if err != nil {
		return fmt.Errorf("failed to send webhook: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("webhook returned status code %d", resp.StatusCode)
	}

	return nil
}

func formatExperience(exp int64) string {
	if exp >= 1000000000 {
		return fmt.Sprintf("%.1fB", float64(exp)/1000000000)
	} else if exp >= 1000000 {
		return fmt.Sprintf("%.1fM", float64(exp)/1000000)
	} else if exp >= 1000 {
		return fmt.Sprintf("%.1fK", float64(exp)/1000)
	}
	return fmt.Sprintf("%d", exp)
}
