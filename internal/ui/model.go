package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"zen-timer/internal/config"
	"zen-timer/internal/storage"
)

type tickMsg time.Time

type viewMode int

const (
	viewTimer viewMode = iota
	viewHistory
)

type focusedElement int

const (
	focusNone focusedElement = iota
	focusNoteInput
)

type Model struct {
	config         *config.Config
	session        *storage.Session
	storage        *storage.Storage
	width          int
	height         int
	startTime      time.Time
	elapsed        time.Duration
	paused         bool
	pomodoroMode   bool
	pomodoroTime   time.Duration
	noteInput      textinput.Model
	todayStats     *DailyStats
	lastTick       time.Time
	mode           viewMode
	history        []*storage.Session
	historyIndex   int
	resumedSession *storage.Session
	focused        focusedElement
}

type DailyStats struct {
	sessions     []*storage.Session
	totalTime    time.Duration
	pomodoroCount int
}

func NewModel(cfg *config.Config, session *storage.Session, store *storage.Storage) Model {
	ti := textinput.New()
	ti.Placeholder = "Type a note... (Press any key to start typing)"
	ti.CharLimit = 200
	ti.Width = 50
	// Don't focus by default

	todaySessions, _ := store.GetTodaySessions()
	stats := calculateDailyStats(todaySessions)

	return Model{
		config:     cfg,
		session:    session,
		storage:    store,
		startTime:  time.Now(),
		noteInput:  ti,
		todayStats: stats,
		lastTick:   time.Now(),
		focused:    focusNone,
	}
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(
		tickCmd(),
		textinput.Blink,
	)
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.noteInput.Width = min(msg.Width-20, 80)

	case tea.KeyMsg:
		// History mode has its own keyboard handling
		if m.mode == viewHistory {
			return m.handleHistoryKeys(msg, cmds)
		}

		// Timer mode keyboard handling
		switch msg.Type {
		case tea.KeyCtrlC:
			m.session.EndTime = time.Now()
			m.session.Duration = m.elapsed
			return m, tea.Quit
		
		case tea.KeyEsc:
			if m.focused == focusNoteInput {
				m.focused = focusNone
				m.noteInput.Blur()
			}
			
		case tea.KeyEnter:
			if m.focused == focusNoteInput && m.noteInput.Value() != "" {
				note := storage.Note{
					Time: time.Now(),
					Text: m.noteInput.Value(),
				}
				m.session.Notes = append(m.session.Notes, note)
				m.noteInput.SetValue("")
			}
			
		default:
			// If focused on input, pass everything to it
			if m.focused == focusNoteInput {
				var cmd tea.Cmd
				m.noteInput, cmd = m.noteInput.Update(msg)
				if cmd != nil {
					cmds = append(cmds, cmd)
				}
				return m, tea.Batch(cmds...)
			}
			
			// Handle unfocused commands
			switch msg.String() {
			case "q", "Q":
				m.session.EndTime = time.Now()
				m.session.Duration = m.elapsed
				return m, tea.Quit
				
			case " ":
				m.paused = !m.paused
				
			case "p", "P":
				m.pomodoroMode = !m.pomodoroMode
				if m.pomodoroMode {
					m.pomodoroTime = time.Duration(m.config.PomodoroMinutes) * time.Minute
					m.startTime = time.Now()
					m.elapsed = 0
					m.session.Pomodoro = true
				} else {
					m.startTime = time.Now()
					m.elapsed = 0
					m.session.Pomodoro = false
				}
				
			case "h", "H":
				m.mode = viewHistory
				m.loadHistory()
				
			default:
				// Any other key focuses the input
				m.focused = focusNoteInput
				m.noteInput.Focus()
				// And send the key to the input
				var cmd tea.Cmd
				m.noteInput, cmd = m.noteInput.Update(msg)
				if cmd != nil {
					cmds = append(cmds, cmd)
				}
			}
		}

	case tickMsg:
		if !m.paused {
			now := time.Now()
			delta := now.Sub(m.lastTick)
			m.lastTick = now
			
			if m.pomodoroMode {
				m.pomodoroTime -= delta
				if m.pomodoroTime <= 0 {
					m.pomodoroTime = 0
					m.paused = true
				}
			} else {
				m.elapsed += delta
			}
		}
		cmds = append(cmds, tickCmd())
	}

	return m, tea.Batch(cmds...)
}

func (m Model) handleHistoryKeys(msg tea.KeyMsg, cmds []tea.Cmd) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q", "Q", "esc":
		m.session.EndTime = time.Now()
		m.session.Duration = m.elapsed
		return m, tea.Quit
		
	case "h", "H":
		m.mode = viewTimer
		
	case "j", "down":
		if len(m.history) > 0 {
			m.historyIndex = min(m.historyIndex+1, len(m.history)-1)
		}
		
	case "k", "up":
		if len(m.history) > 0 {
			m.historyIndex = max(m.historyIndex-1, 0)
		}
		
	case "r", "R":
		if len(m.history) > 0 {
			// Resume selected session
			selected := m.history[m.historyIndex]
			m.resumedSession = selected
			m.session.Project = selected.Project
			m.session.Task = selected.Task
			m.session.Notes = append(m.session.Notes, storage.Note{
				Time: time.Now(),
				Text: fmt.Sprintf("Resumed from session %s", selected.ID),
			})
			m.mode = viewTimer
		}
	}
	
	return m, tea.Batch(cmds...)
}

func (m *Model) loadHistory() {
	sessions, _ := m.storage.LoadSessions()
	// Get last 20 sessions, reversed
	start := max(0, len(sessions)-20)
	m.history = sessions[start:]
	// Reverse to show newest first
	for i, j := 0, len(m.history)-1; i < j; i, j = i+1, j-1 {
		m.history[i], m.history[j] = m.history[j], m.history[i]
	}
	m.historyIndex = 0
}

func (m Model) View() string {
	if m.width == 0 || m.height == 0 {
		return "Loading..."
	}

	if m.mode == viewHistory {
		return m.viewHistory()
	}

	var timeDisplay string
	if m.pomodoroMode {
		minutes := int(m.pomodoroTime.Minutes())
		seconds := int(m.pomodoroTime.Seconds()) % 60
		timeDisplay = fmt.Sprintf("%02d:%02d", minutes, seconds)
	} else {
		hours := int(m.elapsed.Hours())
		minutes := int(m.elapsed.Minutes()) % 60
		seconds := int(m.elapsed.Seconds()) % 60
		timeDisplay = fmt.Sprintf("%02d:%02d:%02d", hours, minutes, seconds)
	}

	timerStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color(m.config.Theme.Primary)).
		Bold(true).
		Width(m.width).
		Height(5).
		Align(lipgloss.Center, lipgloss.Center)

	taskStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color(m.config.Theme.Secondary)).
		Width(m.width).
		Align(lipgloss.Center).
		MarginBottom(2)

	statusStyle := lipgloss.NewStyle().
		Width(m.width).
		Align(lipgloss.Center).
		MarginTop(1)

	var taskDisplay string
	if m.session.Project != "" {
		taskDisplay = fmt.Sprintf("%s / %s", m.session.Project, m.session.Task)
	} else {
		taskDisplay = m.session.Task
	}
	if taskDisplay == "" {
		taskDisplay = "Working..."
	}

	var status string
	if m.paused {
		status = "⏸ PAUSED"
	} else if m.pomodoroMode {
		status = "🍅 POMODORO MODE"
	} else {
		status = "▶ RUNNING"
	}

	timeline := m.renderTimeline()
	notes := m.renderNotes()
	controls := m.renderControls()

	// Box the timer display
	timerBoxStyle := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(m.config.Theme.Primary)).
		Padding(1, 3).
		MarginBottom(2)

	timerContent := lipgloss.JoinVertical(lipgloss.Center,
		taskStyle.Render(taskDisplay),
		timerStyle.Render(timeDisplay),
		statusStyle.Render(status),
	)

	// Note input box - highlight when focused
	borderColor := "#444"
	if m.focused == focusNoteInput {
		borderColor = m.config.Theme.Secondary
		m.noteInput.Placeholder = "Type your note..."
	} else {
		m.noteInput.Placeholder = "Press any key to start typing a note..."
	}
	
	inputBoxStyle := lipgloss.NewStyle().
		Border(lipgloss.NormalBorder()).
		BorderForeground(lipgloss.Color(borderColor)).
		Padding(0, 1).
		Width(min(m.width-10, 80)).
		MarginBottom(2)

	content := lipgloss.JoinVertical(lipgloss.Center,
		timerBoxStyle.Render(timerContent),
		inputBoxStyle.Render(m.noteInput.View()),
		notes,
		"",
		timeline,
		"",
		controls,
	)

	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, content)
}

func (m Model) renderTimeline() string {
	if m.todayStats == nil {
		return ""
	}

	tomatoes := strings.Repeat("🍅", m.todayStats.pomodoroCount)
	totalTime := m.todayStats.totalTime + m.elapsed
	
	timelineStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color(m.config.Theme.Success)).
		Width(m.width).
		Align(lipgloss.Center)

	return timelineStyle.Render(fmt.Sprintf("%s  Today: %s", tomatoes, formatDuration(totalTime)))
}

func (m Model) renderNotes() string {
	if len(m.session.Notes) == 0 {
		return ""
	}

	noteBoxStyle := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(m.config.Theme.Secondary)).
		Padding(0, 1).
		Width(min(m.width-10, 80))

	noteHeaderStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color(m.config.Theme.Primary)).
		Bold(true)

	noteTimeStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#666"))

	noteTextStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#fff")).
		Width(min(m.width-20, 70))

	var notes []string
	start := max(0, len(m.session.Notes)-3)
	for i := start; i < len(m.session.Notes); i++ {
		note := m.session.Notes[i]
		
		header := noteHeaderStyle.Render(fmt.Sprintf("@%s", m.config.Username))
		time := noteTimeStyle.Render(fmt.Sprintf(" • %s", note.Time.Format("3:04 PM")))
		headerLine := header + time
		
		// Wrap long notes
		text := noteTextStyle.Render(note.Text)
		
		noteContent := fmt.Sprintf("%s\n%s", headerLine, text)
		notes = append(notes, noteContent)
	}

	content := strings.Join(notes, "\n\n")
	return noteBoxStyle.Render(content)
}

func (m Model) renderControls() string {
	controlStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#666")).
		Width(m.width).
		Align(lipgloss.Center)

	if m.focused == focusNoteInput {
		return controlStyle.Render("ESC: Stop typing  •  Enter: Save note")
	}
	
	return controlStyle.Render("Space: Pause/Resume  •  P: Toggle Pomodoro  •  H: History  •  Q: Quit  •  Any key: Type note")
}

func (m Model) viewHistory() string {
	titleStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color(m.config.Theme.Primary)).
		Bold(true).
		Width(m.width).
		Align(lipgloss.Center).
		MarginBottom(2)

	if len(m.history) == 0 {
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center,
			titleStyle.Render("No sessions found\n\nPress H to return"))
	}

	listStyle := lipgloss.NewStyle().
		Width(min(m.width-10, 100)).
		Align(lipgloss.Left)

	selectedStyle := lipgloss.NewStyle().
		Background(lipgloss.Color(m.config.Theme.Primary)).
		Foreground(lipgloss.Color("#000")).
		Width(min(m.width-10, 100))

	normalStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#ccc")).
		Width(min(m.width-10, 100))

	var items []string
	items = append(items, titleStyle.Render("📜 Session History"))

	for i, session := range m.history {
		project := session.Project
		if project == "" {
			project = "(no project)"
		}

		line := fmt.Sprintf("%s  %-15s  %-30s  %s  %d notes",
			session.StartTime.Format("Jan 02 15:04"),
			project,
			truncate(session.Task, 30),
			formatDuration(session.Duration),
			len(session.Notes),
		)

		if i == m.historyIndex {
			items = append(items, selectedStyle.Render("> "+line))
		} else {
			items = append(items, normalStyle.Render("  "+line))
		}
	}

	items = append(items, "")
	items = append(items, "")
	
	controlStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#666")).
		Width(m.width).
		Align(lipgloss.Center)
	
	items = append(items, controlStyle.Render("↑/k: Up  •  ↓/j: Down  •  R: Resume  •  H: Back to Timer"))

	content := listStyle.Render(strings.Join(items, "\n"))
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, content)
}

func (m Model) GetSession() *storage.Session {
	return m.session
}

func tickCmd() tea.Cmd {
	return tea.Tick(time.Second, func(t time.Time) tea.Msg {
		return tickMsg(t)
	})
}

func calculateDailyStats(sessions []*storage.Session) *DailyStats {
	stats := &DailyStats{}
	for _, s := range sessions {
		stats.totalTime += s.Duration
		if s.Pomodoro {
			stats.pomodoroCount++
		}
	}
	return stats
}

func formatDuration(d time.Duration) string {
	hours := int(d.Hours())
	minutes := int(d.Minutes()) % 60
	return fmt.Sprintf("%dh %dm", hours, minutes)
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen-3] + "..."
}