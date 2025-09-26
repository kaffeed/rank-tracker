# WiseOldMan Rank-Up Tracker

A configurable application that queries the WiseOldMan API to identify clan members eligible for rank-ups based on customizable criteria such as activity, time in clan, experience levels, and more. Automatically generates reports and sends notifications to Discord.

## Features

- **🎯 Intelligent Rule Engine**: Configurable criteria for rank-up eligibility
- **📊 Activity Analysis**: Tracks member activity using WiseOldMan gain data
- **⏰ Tenure Tracking**: Considers time spent in the clan
- **🚫 Role Exclusions**: Prevents promoting already high-ranking members
- **📝 Multiple Output Formats**: JSON reports and human-readable summaries
- **🔔 Discord Integration**: Automated webhook notifications with rich embeds
- **🛡️ Dry Run Mode**: Test configurations without sending notifications

## Installation

1. **Download or Build**
   ```bash
   # Option 1: Build from source
   git clone <repository-url>
   cd rank-tracker
   go build -o rank-tracker .

   # Option 2: Download pre-built binary (if available)
   # Download from releases page
   ```

2. **Configuration**
   ```bash
   # Copy the example configuration
   cp config.yaml my-clan-config.yaml

   # Edit with your clan's settings
   nano my-clan-config.yaml
   ```

## Configuration

Edit `config.yaml` with your clan's specific settings:

```yaml
# WiseOldMan group ID (find this in your group URL)
group_id: 139

# Maximum rank for promotions
max_rank: "general"

# Discord webhook URL
discord_webhook: "https://discord.com/api/webhooks/YOUR_WEBHOOK_URL"

# Eligibility criteria
criteria:
  min_days_in_clan: 30        # Minimum days as member
  max_days_inactive: 14       # Maximum days since last activity
  min_total_exp: 50000000     # Minimum total experience
  exclude_roles:              # Roles exempt from promotion
    - "leader"
    - "administrator"

# Activity requirements
activity_requirements:
  period: "month"             # Time period to check (day/week/month/year)
  min_exp_gained: 1000000     # Minimum XP gained in period
```

### Finding Your Group ID

1. Go to [wiseoldman.net](https://wiseoldman.net)
2. Navigate to your group page
3. The group ID is in the URL: `wiseoldman.net/groups/[GROUP_ID]`

### Setting Up Discord Webhook

1. In Discord, go to Server Settings → Integrations → Webhooks
2. Create a new webhook for your desired channel
3. Copy the webhook URL to your config file

## Usage

### Basic Usage

```bash
# Run with default config file (config.yaml)
./rank-tracker

# Use custom config file
./rank-tracker -config my-clan-config.yaml

# Specify custom output directory
./rank-tracker -output ./reports

# Enable verbose logging
./rank-tracker -verbose
```

### Dry Run Mode

Test your configuration without sending Discord notifications:

```bash
./rank-tracker -dry-run
```

### Command Line Options

- `-config string`: Path to configuration file (default: "config.yaml")
- `-output string`: Directory for output files (default: "output")
- `-dry-run`: Run without sending Discord notifications
- `-verbose`: Enable detailed logging

## Output Files

The application generates three types of output files in the specified directory:

1. **`eligible_members_TIMESTAMP.json`**: JSON list of eligible members with detailed scoring
2. **`full_report_TIMESTAMP.json`**: Complete report including all members and their evaluation results
3. **`summary_TIMESTAMP.txt`**: Human-readable summary for quick review

## Rule Engine

### Eligibility Criteria

Members are evaluated against the following criteria:

1. **Role Exclusion**: Members with excluded roles are automatically ineligible
2. **Clan Tenure**: Must be in clan for minimum number of days
3. **Activity Level**: Must not be inactive for more than maximum days
4. **Experience Threshold**: Must have minimum total experience
5. **Recent Activity**: Must have gained minimum XP in the specified period
6. **Rank Ceiling**: Must be below the configured maximum rank

### Rank Hierarchy

The application understands the following rank hierarchy (lowest to highest):

`member` → `member+` → `recruit` → `corporal` → `sergeant` → `lieutenant` → `captain` → `general` → `admin` → `administrator` → `deputy_owner` → `owner` → `leader`

## Discord Notifications

The Discord webhook sends rich embed messages containing:

- **📊 Summary Statistics**: Total members, eligible count
- **👥 Eligible Members List**: Display names, current roles, and key stats
- **📈 Activity Metrics**: Average tenure, inactivity, and experience data
- **🎨 Color Coding**: Green for eligible members, orange when none found

## Automation

### Cron Job Setup

Run automatically using cron:

```bash
# Edit crontab
crontab -e

# Run daily at 9 AM
0 9 * * * /path/to/rank-tracker -config /path/to/config.yaml

# Run weekly on Sundays at 10 AM
0 10 * * 0 /path/to/rank-tracker -config /path/to/config.yaml
```

### Systemd Timer (Linux)

Create a systemd service and timer for more advanced scheduling:

```ini
# /etc/systemd/system/rank-tracker.service
[Unit]
Description=WiseOldMan Rank-Up Tracker
After=network.target

[Service]
Type=oneshot
ExecStart=/path/to/rank-tracker -config /path/to/config.yaml
User=your-user
Group=your-group

# /etc/systemd/system/rank-tracker.timer
[Unit]
Description=Run rank-tracker weekly
Requires=rank-tracker.service

[Timer]
OnCalendar=weekly
Persistent=true

[Install]
WantedBy=timers.target
```

## Troubleshooting

### Common Issues

1. **"Failed to fetch group details"**
   - Verify your group ID is correct
   - Check internet connectivity
   - Ensure the group exists and is public

2. **"Failed to load configuration"**
   - Verify the config file path and format
   - Check YAML syntax (use a YAML validator)

3. **"Webhook returned status code XXX"**
   - Verify Discord webhook URL is correct
   - Check webhook permissions in Discord
   - Ensure the webhook hasn't been deleted

4. **"Could not fetch gains for player"**
   - This is often expected for inactive players
   - The application will continue processing other members
   - Consider adjusting `max_days_inactive` setting

### Verbose Logging

Enable verbose logging to debug issues:

```bash
./rank-tracker -verbose
```

This provides detailed information about:
- API requests and responses
- Rule engine evaluation steps
- File generation process
- Discord notification attempts

## Contributing

1. Fork the repository
2. Create a feature branch
3. Make your changes
4. Add tests if applicable
5. Submit a pull request

## License

[Add your license information here]

## Support

- **Issues**: Report bugs and feature requests on GitHub
- **Documentation**: Check this README and inline code comments
- **WiseOldMan API**: Refer to [WiseOldMan API documentation](https://docs.wiseoldman.net)

---

**Note**: This application respects WiseOldMan's API rate limits and includes appropriate error handling for network issues. Always test with `-dry-run` before deploying to production.