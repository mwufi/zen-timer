# Zen Timer 🧘‍♂️⏱️

A beautiful terminal timer for tracking your work sessions with Pomodoro support, built in Go.

## Features

- 🎯 **Full-screen terminal UI** - Beautiful, distraction-free timer display
- 🍅 **Pomodoro mode** - Toggle between regular and 25-minute Pomodoro sessions
- 📁 **Project organization** - Tag your sessions with projects (e.g., `timer myproject/fix bugs`)
- 📝 **Live notes** - Capture thoughts while the timer runs
- 📊 **Statistics** - View your time tracking stats by day, week, or month
- 🤖 **AI Integration** - MCP server for querying your time data with AI assistants
- 💾 **Persistent storage** - All sessions saved in JSONL format

## Installation

```bash
go install zen-timer
```

Or build from source:

```bash
go build -o timer
```

## Usage

### Start a timer

```bash
# Simple timer
timer working on stuff

# With project tag
timer myproject/implement feature

# Start and immediately enter pomodoro mode
timer studying
# Then press 'p' to toggle pomodoro mode
```

### Timer Controls

- **Space** - Pause/Resume timer
- **P** - Toggle Pomodoro mode (25-minute countdown)
- **Enter** - Save a note (while timer is running)
- **Q** or **Ctrl+C** - Quit and save session

### View Statistics

```bash
# Overall summary
timer stats

# Today's sessions
timer stats -t
timer stats --today

# This week
timer stats -w
timer stats --week

# This month
timer stats -m
timer stats --month
```

## Configuration

Configuration is stored in `~/.zen-timer/config.json`:

```json
{
  "data_dir": "~/.zen-timer",
  "pomodoro_minutes": 25,
  "break_minutes": 5,
  "theme": {
    "primary": "#FF6B6B",
    "secondary": "#4ECDC4",
    "success": "#95E1D3",
    "warning": "#F4A261",
    "error": "#E63946"
  },
  "daily_goal": "8h0m0s"
}
```

## Data Storage

Sessions are stored in JSONL format in `~/.zen-timer/data/YYYY-MM.jsonl`:

```json
{"id":"20240102-150405","project":"myproject","task":"implement feature","start_time":"2024-01-02T15:04:05Z","end_time":"2024-01-02T15:34:05Z","duration":1800000000000,"notes":[{"time":"2024-01-02T15:10:00Z","text":"Remember to add tests"}],"pomodoro":true}
```

## MCP Server for AI Integration

The MCP server allows AI assistants to query your time tracking data:

```bash
# Run the MCP server
go run mcp/server.go
```

Available tools:
- `get_sessions` - Retrieve sessions with optional filters
- `get_stats` - Get statistics for different time periods
- `search_notes` - Search through your session notes

## Development

```bash
# Install dependencies
go mod download

# Run tests
go test ./...

# Build
go build -o timer
```

## License

MIT