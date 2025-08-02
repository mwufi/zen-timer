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

type Model struct {
	config       *config.Config
	session      *storage.Session
	storage      *storage.Storage
	width        int
	height       int
	startTime    time.Time
	elapsed      time.Duration
	paused       bool
	pomodoroMode bool
	pomodoroTime time.Duration
	noteInput    textinput.Model
	todayStats   *DailyStats
	lastTick     time.Time
}

type DailyStats struct {
	sessions     []*storage.Session
	totalTime    time.Duration
	pomodoroCount int
}

func NewModel(cfg *config.Config, session *storage.Session, store *storage.Storage) Model {
	ti := textinput.New()
	ti.Placeholder = "Type a note..."
	ti.CharLimit = 200
	ti.Width = 50
	ti.Focus()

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
		switch msg.Type {
		case tea.KeyCtrlC:
			m.session.EndTime = time.Now()
			m.session.Duration = m.elapsed
			return m, tea.Quit
		
		case tea.KeySpace:
			if m.noteInput.Value() == "" {
				m.paused = !m.paused
			} else {
				// Let space go through to text input if typing
				var cmd tea.Cmd
				m.noteInput, cmd = m.noteInput.Update(msg)
				if cmd != nil {
					cmds = append(cmds, cmd)
				}
			}
		
		case tea.KeyEnter:
			if m.noteInput.Value() != "" {
				note := storage.Note{
					Time: time.Now(),
					Text: m.noteInput.Value(),
				}
				m.session.Notes = append(m.session.Notes, note)
				m.noteInput.SetValue("")
			}

		default:
			switch msg.String() {
			case "q":
				if m.noteInput.Value() == "" {
					m.session.EndTime = time.Now()
					m.session.Duration = m.elapsed
					return m, tea.Quit
				}
			case "p":
				if m.noteInput.Value() == "" {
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
				}
			}
			
			// Always pass keyboard input to text input
			var cmd tea.Cmd
			m.noteInput, cmd = m.noteInput.Update(msg)
			if cmd != nil {
				cmds = append(cmds, cmd)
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

func (m Model) View() string {
	if m.width == 0 || m.height == 0 {
		return "Loading..."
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

	content := lipgloss.JoinVertical(lipgloss.Center,
		taskStyle.Render(taskDisplay),
		timerStyle.Render(timeDisplay),
		statusStyle.Render(status),
		"",
		m.noteInput.View(),
		"",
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

	noteStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#888")).
		Width(min(m.width-10, 80)).
		Align(lipgloss.Left)

	var notes []string
	start := max(0, len(m.session.Notes)-3)
	for i := start; i < len(m.session.Notes); i++ {
		note := m.session.Notes[i]
		notes = append(notes, fmt.Sprintf("• %s", note.Text))
	}

	return noteStyle.Render(strings.Join(notes, "\n"))
}

func (m Model) renderControls() string {
	controlStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#666")).
		Width(m.width).
		Align(lipgloss.Center)

	return controlStyle.Render("Space: Pause/Resume  •  P: Toggle Pomodoro  •  Q: Quit")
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