package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/kaffeed/rank-tracker/internal/api"
	"github.com/kaffeed/rank-tracker/internal/config"
	"github.com/kaffeed/rank-tracker/internal/discord"
	"github.com/kaffeed/rank-tracker/internal/rules"
)

func main() {
	var (
		configFile = flag.String("config", "config.yaml", "Path to configuration file")
		outputDir  = flag.String("output", "output", "Directory for output files")
		dryRun     = flag.Bool("dry-run", false, "Run without sending Discord notifications")
		verbose    = flag.Bool("verbose", false, "Enable verbose logging")
	)
	flag.Parse()

	if *verbose {
		log.SetFlags(log.LstdFlags | log.Lshortfile)
	}

	// Load configuration
	cfg, err := config.LoadConfig(*configFile)
	if err != nil {
		log.Fatalf("Failed to load configuration: %v", err)
	}

	log.Printf("Loaded configuration for group ID: %d", cfg.GroupID)

	// Initialize API client
	apiClient := api.NewClient()

	// Fetch group details
	log.Printf("Fetching group details...")
	groupDetails, err := apiClient.GetGroupDetails(cfg.GroupID)
	if err != nil {
		log.Fatalf("Failed to fetch group details: %v", err)
	}

	log.Printf("Found group '%s' with %d members", groupDetails.Name, groupDetails.MemberCount)

	// Initialize rule engine
	ruleEngine := rules.NewEngine(cfg, apiClient)

	// Evaluate member eligibility
	log.Printf("Evaluating member eligibility...")
	results, err := ruleEngine.EvaluateEligibility(groupDetails.Memberships)
	if err != nil {
		log.Fatalf("Failed to evaluate member eligibility: %v", err)
	}

	// Get eligible members
	eligible := ruleEngine.GetEligibleMembers(results)
	log.Printf("Found %d eligible members out of %d total", len(eligible), len(results))

	// Create output directory
	if err := os.MkdirAll(*outputDir, 0755); err != nil {
		log.Fatalf("Failed to create output directory: %v", err)
	}

	// Generate output files
	if err := generateOutputFiles(*outputDir, groupDetails, results, eligible); err != nil {
		log.Fatalf("Failed to generate output files: %v", err)
	}

	// Send Discord notification (unless dry run)
	if !*dryRun && cfg.DiscordWebhook != "" {
		log.Printf("Sending Discord notification...")
		discordClient := discord.NewClient(cfg.DiscordWebhook)

		if err := discordClient.SendRankUpReport(groupDetails.Name, eligible, groupDetails.MemberCount); err != nil {
			log.Printf("Warning: Failed to send Discord notification: %v", err)
		} else {
			log.Printf("Discord notification sent successfully")
		}
	} else if *dryRun {
		log.Printf("Dry run mode: Skipping Discord notification")
	}

	log.Printf("Rank-up eligibility check completed successfully!")
}

func generateOutputFiles(outputDir string, group *api.GroupDetails, allResults []rules.EligibilityResult, eligible []rules.EligibilityResult) error {
	timestamp := time.Now().Format("2006-01-02_15-04-05")

	// Generate eligible members file
	eligibleFile := filepath.Join(outputDir, fmt.Sprintf("eligible_members_%s.json", timestamp))
	if err := writeJSONFile(eligibleFile, eligible); err != nil {
		return fmt.Errorf("failed to write eligible members file: %w", err)
	}
	log.Printf("Eligible members written to: %s", eligibleFile)

	// Generate full report file
	fullReport := map[string]interface{}{
		"group": map[string]interface{}{
			"id":           group.ID,
			"name":         group.Name,
			"member_count": group.MemberCount,
		},
		"timestamp":     time.Now(),
		"total_members": len(allResults),
		"eligible_count": len(eligible),
		"all_results":   allResults,
	}

	reportFile := filepath.Join(outputDir, fmt.Sprintf("full_report_%s.json", timestamp))
	if err := writeJSONFile(reportFile, fullReport); err != nil {
		return fmt.Errorf("failed to write full report file: %w", err)
	}
	log.Printf("Full report written to: %s", reportFile)

	// Generate summary file for easy reading
	summaryFile := filepath.Join(outputDir, fmt.Sprintf("summary_%s.txt", timestamp))
	if err := writeSummaryFile(summaryFile, group, allResults, eligible); err != nil {
		return fmt.Errorf("failed to write summary file: %w", err)
	}
	log.Printf("Summary written to: %s", summaryFile)

	return nil
}

func writeJSONFile(filename string, data interface{}) error {
	file, err := os.Create(filename)
	if err != nil {
		return err
	}
	defer file.Close()

	encoder := json.NewEncoder(file)
	encoder.SetIndent("", "  ")
	return encoder.Encode(data)
}

func writeSummaryFile(filename string, group *api.GroupDetails, allResults []rules.EligibilityResult, eligible []rules.EligibilityResult) error {
	file, err := os.Create(filename)
	if err != nil {
		return err
	}
	defer file.Close()

	fmt.Fprintf(file, "RANK-UP ELIGIBILITY SUMMARY\n")
	fmt.Fprintf(file, "===========================\n\n")
	fmt.Fprintf(file, "Group: %s (ID: %d)\n", group.Name, group.ID)
	fmt.Fprintf(file, "Total Members: %d\n", len(allResults))
	fmt.Fprintf(file, "Eligible for Rank-Up: %d\n", len(eligible))
	fmt.Fprintf(file, "Generated: %s\n\n", time.Now().Format("2006-01-02 15:04:05"))

	if len(eligible) > 0 {
		fmt.Fprintf(file, "ELIGIBLE MEMBERS:\n")
		fmt.Fprintf(file, "-----------------\n")
		for i, result := range eligible {
			fmt.Fprintf(file, "%d. %s (%s → %s)\n", i+1, result.Member.Player.DisplayName, result.CurrentRank, result.NextRank)
			fmt.Fprintf(file, "   Experience: %d\n", result.Member.Player.Exp)
			if expGained, ok := result.ActivityData["exp_gained"].(int64); ok {
				fmt.Fprintf(file, "   Recent XP gained: %d\n", expGained)
			}
			if tenureInfo, ok := result.ActivityData["tenure_info"].(map[string]interface{}); ok {
				if daysInClan, ok := tenureInfo["days_in_clan"].(int); ok {
					fmt.Fprintf(file, "   Days in clan: %d\n", daysInClan)
				}
			}
			if rankChangeInfo, ok := result.ActivityData["rank_change_info"].(map[string]interface{}); ok {
				if daysSince, ok := rankChangeInfo["days_since_change"].(int); ok {
					fmt.Fprintf(file, "   Days since last rank change: %d\n", daysSince)
				}
			}
			fmt.Fprintf(file, "\n")
		}
	} else {
		fmt.Fprintf(file, "No members are currently eligible for rank-up.\n")
	}

	return nil
}
