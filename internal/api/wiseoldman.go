package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

const (
	BaseURL = "https://api.wiseoldman.net/v2"
)

type Client struct {
	httpClient *http.Client
}

func NewClient() *Client {
	return &Client{
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

type GroupDetails struct {
	ID          int          `json:"id"`
	Name        string       `json:"name"`
	ClanChat    string       `json:"clanChat"`
	Description string       `json:"description"`
	Verified    bool         `json:"verified"`
	CreatedAt   time.Time    `json:"createdAt"`
	UpdatedAt   time.Time    `json:"updatedAt"`
	Memberships []Membership `json:"memberships"`
	MemberCount int          `json:"memberCount"`
}

type Membership struct {
	PlayerID  int       `json:"playerId"`
	GroupID   int       `json:"groupId"`
	Role      string    `json:"role"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
	Player    Player    `json:"player"`
}

type Player struct {
	ID             int        `json:"id"`
	Username       string     `json:"username"`
	DisplayName    string     `json:"displayName"`
	Type           string     `json:"type"`
	Build          string     `json:"build"`
	Country        *string    `json:"country"`
	Status         string     `json:"status"`
	Patron         bool       `json:"patron"`
	Exp            int64      `json:"exp"`
	EHP            float64    `json:"ehp"`
	EHB            float64    `json:"ehb"`
	TTM            float64    `json:"ttm"`
	TT200M         float64    `json:"tt200m"`
	RegisteredAt   time.Time  `json:"registeredAt"`
	UpdatedAt      time.Time  `json:"updatedAt"`
	LastChangedAt  time.Time  `json:"lastChangedAt"`
	LastImportedAt *time.Time `json:"lastImportedAt"`
}

type PlayerGains struct {
	StartsAt time.Time `json:"startsAt"`
	EndsAt   time.Time `json:"endsAt"`
	Data     GainsData `json:"data"`
}

type GainsData struct {
	Skills   map[string]SkillGains    `json:"skills"`
	Bosses   map[string]BossGains     `json:"bosses"`
	Computed map[string]ComputedGains `json:"computed"`
}

type SkillGains struct {
	Metric     string     `json:"metric"`
	Experience GainMetric `json:"experience"`
	EHP        GainMetric `json:"ehp"`
	Rank       GainMetric `json:"rank"`
	Level      GainMetric `json:"level"`
}

type BossGains struct {
	Metric string     `json:"metric"`
	EHB    GainMetric `json:"ehb"`
	Rank   GainMetric `json:"rank"`
	Kills  GainMetric `json:"kills"`
}

type ComputedGains struct {
	Metric string     `json:"metric"`
	Value  GainMetric `json:"value"`
	Rank   GainMetric `json:"rank"`
}

type GainMetric struct {
	Gained float64 `json:"gained"`
	Start  float64 `json:"start"`
	End    float64 `json:"end"`
}

type GroupGainEntry struct {
	Player Player `json:"player"`
	Data   struct {
		Gained int64 `json:"gained"`
		Start  int64 `json:"start"`
		End    int64 `json:"end"`
	} `json:"data"`
	StartDate time.Time `json:"startDate"`
	EndDate   time.Time `json:"endDate"`
}

func (c *Client) GetGroupDetails(groupID int) (*GroupDetails, error) {
	url := fmt.Sprintf("%s/groups/%d", BaseURL, groupID)

	resp, err := c.httpClient.Get(url)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch group details: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("API returned status %d for group %d", resp.StatusCode, groupID)
	}

	var group GroupDetails
	if err := json.NewDecoder(resp.Body).Decode(&group); err != nil {
		return nil, fmt.Errorf("failed to decode group details: %w", err)
	}

	return &group, nil
}

func (c *Client) GetPlayerGains(username, period string) (*PlayerGains, error) {
	url := fmt.Sprintf("%s/players/%s/gained?period=%s", BaseURL, username, period)

	resp, err := c.httpClient.Get(url)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch player gains for %s: %w", username, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("API returned status %d for player %s", resp.StatusCode, username)
	}

	var gains PlayerGains
	if err := json.NewDecoder(resp.Body).Decode(&gains); err != nil {
		return nil, fmt.Errorf("failed to decode player gains: %w", err)
	}

	return &gains, nil
}

func (c *Client) GetGroupGains(groupID int, period string) ([]GroupGainEntry, error) {
	// Add metric=overall to get total experience gains (required by API)
	url := fmt.Sprintf("%s/groups/%d/gained?period=%s&metric=overall", BaseURL, groupID, period)

	resp, err := c.httpClient.Get(url)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch group gains for group %d: %w", groupID, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		// Enhanced error with response body for debugging
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("API returned status %d for group gains %d: %s", resp.StatusCode, groupID, string(body))
	}

	var gains []GroupGainEntry
	if err := json.NewDecoder(resp.Body).Decode(&gains); err != nil {
		return nil, fmt.Errorf("failed to decode group gains: %w", err)
	}

	return gains, nil
}

// GetTotalBossKills calculates total boss kills from PlayerGains
func GetTotalBossKills(gains *PlayerGains) int {
	if gains == nil {
		return 0
	}

	totalKills := 0
	for _, bossGains := range gains.Data.Bosses {
		totalKills += int(bossGains.Kills.Gained)
	}

	return totalKills
}
