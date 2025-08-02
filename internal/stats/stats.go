package stats

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"zen-timer/internal/storage"
)

type Stats struct {
	sessions []*storage.Session
}

func New(sessions []*storage.Session) *Stats {
	return &Stats{sessions: sessions}
}

func (s *Stats) Summary() string {
	if len(s.sessions) == 0 {
		return "No sessions recorded yet. Start tracking with: timer [project/]task"
	}

	titleStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("#FF6B6B")).
		MarginBottom(1)

	headerStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("#4ECDC4"))

	var output []string
	output = append(output, titleStyle.Render("📊 Time Tracking Summary"))
	output = append(output, "")

	// Overall stats
	totalTime, avgSession, totalSessions := s.calculateOverallStats()
	output = append(output, headerStyle.Render("Overall Statistics:"))
	output = append(output, fmt.Sprintf("  Total Sessions: %d", totalSessions))
	output = append(output, fmt.Sprintf("  Total Time: %s", formatDuration(totalTime)))
	output = append(output, fmt.Sprintf("  Average Session: %s", formatDuration(avgSession)))
	output = append(output, "")

	// Project breakdown
	projectStats := s.calculateProjectStats()
	if len(projectStats) > 0 {
		output = append(output, headerStyle.Render("Time by Project:"))
		for project, duration := range projectStats {
			if project == "" {
				project = "(no project)"
			}
			output = append(output, fmt.Sprintf("  %-20s %s", project, formatDuration(duration)))
		}
		output = append(output, "")
	}

	// Recent sessions
	output = append(output, headerStyle.Render("Recent Sessions:"))
	recent := s.getRecentSessions(5)
	for _, session := range recent {
		project := session.Project
		if project == "" {
			project = "(no project)"
		}
		output = append(output, fmt.Sprintf("  %s - %-15s %-30s %s",
			session.StartTime.Format("Jan 02 15:04"),
			project,
			truncate(session.Task, 30),
			formatDuration(session.Duration),
		))
	}

	return strings.Join(output, "\n")
}

func (s *Stats) TodayStats() string {
	today := time.Now()
	todaySessions := s.filterByDate(today)

	if len(todaySessions) == 0 {
		return "No sessions recorded today. Start tracking with: timer [project/]task"
	}

	titleStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("#FF6B6B"))

	var output []string
	output = append(output, titleStyle.Render(fmt.Sprintf("📅 Today (%s)", today.Format("Monday, Jan 2"))))
	output = append(output, "")

	totalTime := s.calculateTotalTime(todaySessions)
	pomodoroCount := s.countPomodoros(todaySessions)

	output = append(output, fmt.Sprintf("Total Time: %s", formatDuration(totalTime)))
	output = append(output, fmt.Sprintf("Sessions: %d", len(todaySessions)))
	output = append(output, fmt.Sprintf("Pomodoros: %d 🍅", pomodoroCount))
	output = append(output, "")

	output = append(output, "Sessions:")
	for _, session := range todaySessions {
		project := session.Project
		if project == "" {
			project = "(no project)"
		}
		output = append(output, fmt.Sprintf("  %s - %-15s %-30s %s",
			session.StartTime.Format("15:04"),
			project,
			truncate(session.Task, 30),
			formatDuration(session.Duration),
		))
	}

	return strings.Join(output, "\n")
}

func (s *Stats) WeekStats() string {
	now := time.Now()
	weekStart := now.AddDate(0, 0, -int(now.Weekday()))
	weekSessions := s.filterByWeek(weekStart)

	titleStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("#FF6B6B"))

	var output []string
	output = append(output, titleStyle.Render(fmt.Sprintf("📊 Week of %s", weekStart.Format("Jan 2, 2006"))))
	output = append(output, "")

	// Daily breakdown
	dailyStats := make(map[string]time.Duration)
	for _, session := range weekSessions {
		day := session.StartTime.Format("Monday")
		dailyStats[day] += session.Duration
	}

	days := []string{"Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"}
	for _, day := range days {
		duration := dailyStats[day]
		bar := makeBar(duration, 8*time.Hour, 40)
		output = append(output, fmt.Sprintf("%-10s %s %s", day[:3], bar, formatDuration(duration)))
	}

	output = append(output, "")
	totalTime := s.calculateTotalTime(weekSessions)
	output = append(output, fmt.Sprintf("Total: %s", formatDuration(totalTime)))

	return strings.Join(output, "\n")
}

func (s *Stats) MonthStats() string {
	now := time.Now()
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	monthSessions := s.filterByMonth(monthStart)

	titleStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("#FF6B6B"))

	var output []string
	output = append(output, titleStyle.Render(fmt.Sprintf("📊 %s %d", monthStart.Format("January"), monthStart.Year())))
	output = append(output, "")

	// Project breakdown for the month
	projectStats := make(map[string]time.Duration)
	for _, session := range monthSessions {
		project := session.Project
		if project == "" {
			project = "(no project)"
		}
		projectStats[project] += session.Duration
	}

	// Sort projects by time
	type projectTime struct {
		name     string
		duration time.Duration
	}
	var projects []projectTime
	for name, duration := range projectStats {
		projects = append(projects, projectTime{name, duration})
	}
	sort.Slice(projects, func(i, j int) bool {
		return projects[i].duration > projects[j].duration
	})

	output = append(output, "Time by Project:")
	for _, p := range projects {
		percentage := float64(p.duration) / float64(s.calculateTotalTime(monthSessions)) * 100
		output = append(output, fmt.Sprintf("  %-20s %s (%.1f%%)",
			p.name,
			formatDuration(p.duration),
			percentage,
		))
	}

	output = append(output, "")
	totalTime := s.calculateTotalTime(monthSessions)
	output = append(output, fmt.Sprintf("Total: %s", formatDuration(totalTime)))
	output = append(output, fmt.Sprintf("Sessions: %d", len(monthSessions)))

	return strings.Join(output, "\n")
}

func (s *Stats) calculateOverallStats() (totalTime time.Duration, avgSession time.Duration, totalSessions int) {
	totalSessions = len(s.sessions)
	if totalSessions == 0 {
		return
	}

	for _, session := range s.sessions {
		totalTime += session.Duration
	}

	avgSession = totalTime / time.Duration(totalSessions)
	return
}

func (s *Stats) calculateProjectStats() map[string]time.Duration {
	projectStats := make(map[string]time.Duration)
	for _, session := range s.sessions {
		projectStats[session.Project] += session.Duration
	}
	return projectStats
}

func (s *Stats) calculateTotalTime(sessions []*storage.Session) time.Duration {
	var total time.Duration
	for _, session := range sessions {
		total += session.Duration
	}
	return total
}

func (s *Stats) countPomodoros(sessions []*storage.Session) int {
	count := 0
	for _, session := range sessions {
		if session.Pomodoro {
			count++
		}
	}
	return count
}

func (s *Stats) getRecentSessions(n int) []*storage.Session {
	if len(s.sessions) <= n {
		return s.sessions
	}
	return s.sessions[len(s.sessions)-n:]
}

func (s *Stats) filterByDate(date time.Time) []*storage.Session {
	dateStr := date.Format("2006-01-02")
	var filtered []*storage.Session
	for _, session := range s.sessions {
		if session.StartTime.Format("2006-01-02") == dateStr {
			filtered = append(filtered, session)
		}
	}
	return filtered
}

func (s *Stats) filterByWeek(weekStart time.Time) []*storage.Session {
	weekEnd := weekStart.AddDate(0, 0, 7)
	var filtered []*storage.Session
	for _, session := range s.sessions {
		if session.StartTime.After(weekStart) && session.StartTime.Before(weekEnd) {
			filtered = append(filtered, session)
		}
	}
	return filtered
}

func (s *Stats) filterByMonth(monthStart time.Time) []*storage.Session {
	monthEnd := monthStart.AddDate(0, 1, 0)
	var filtered []*storage.Session
	for _, session := range s.sessions {
		if session.StartTime.After(monthStart) && session.StartTime.Before(monthEnd) {
			filtered = append(filtered, session)
		}
	}
	return filtered
}

func formatDuration(d time.Duration) string {
	hours := int(d.Hours())
	minutes := int(d.Minutes()) % 60
	if hours > 0 {
		return fmt.Sprintf("%dh %dm", hours, minutes)
	}
	return fmt.Sprintf("%dm", minutes)
}

func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen-3] + "..."
}

func makeBar(value, max time.Duration, width int) string {
	if max == 0 {
		return strings.Repeat("░", width)
	}
	
	filled := int(float64(value) / float64(max) * float64(width))
	if filled > width {
		filled = width
	}
	
	return strings.Repeat("█", filled) + strings.Repeat("░", width-filled)
}