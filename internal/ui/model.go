package ui

import (
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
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
	viewNotes
	viewSettings
)

type focusedElement int

const (
	focusNone focusedElement = iota
	focusNoteInput
	focusTaskEdit
)

type Tab struct {
	Name string
	Mode viewMode
	Icon string
}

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
	taskEdit       textinput.Model
	todayStats     *DailyStats
	lastTick       time.Time
	mode           viewMode
	history        []*storage.Session
	historyIndex   int
	resumedSession *storage.Session
	focused        focusedElement
	tabs           []Tab
	activeTab      int
	allNotes       []NoteWithSession
	viewport       viewport.Model
	notesList      list.Model
	ready          bool
}

type NoteWithSession struct {
	Note      storage.Note
	Session   *storage.Session
	Timestamp time.Time
}

// Implement list.Item interface
func (n NoteWithSession) FilterValue() string {
	return n.Note.Text
}

// Custom item delegate for rendering notes
type noteDelegate struct {
	config *config.Config
}

func (d noteDelegate) Height() int {
	return 3 // 2 lines + separator
}

func (d noteDelegate) Spacing() int {
	return 0 // No spacing between items
}

func (d noteDelegate) Update(msg tea.Msg, m *list.Model) tea.Cmd {
	return nil
}

func (d noteDelegate) Render(w io.Writer, m list.Model, index int, listItem list.Item) {
	item, ok := listItem.(NoteWithSession)
	if !ok {
		return
	}

	isSelected := index == m.Index()
	width := min(m.Width()-4, 100)
	
	// Compact style - no borders
	var lineStyle lipgloss.Style
	if isSelected {
		lineStyle = lipgloss.NewStyle().
			Background(lipgloss.Color("#1a1a1a")).
			Width(width)
	} else {
		lineStyle = lipgloss.NewStyle().
			Width(width)
	}

	// Selection indicator
	var prefix string
	if isSelected {
		prefix = lipgloss.NewStyle().
			Foreground(lipgloss.Color(d.config.Theme.Primary)).
			Bold(true).
			Render("▸ ")
	} else {
		prefix = "  "
	}

	// Compact header with all info on one line
	userStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color(d.config.Theme.Primary)).
		Bold(true)

	timeStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#666"))

	projectStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color(d.config.Theme.Secondary))

	// Text style - truncate long notes
	textStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#ccc"))

	// Build compact header
	user := userStyle.Render(d.config.Username)
	timeStr := timeStyle.Render(item.Note.Time.Format("Jan 02 15:04"))
	project := ""
	if item.Session.Project != "" {
		project = projectStyle.Render(fmt.Sprintf(" %s", item.Session.Project))
	}
	
	// Truncate text to fit on one line
	maxTextWidth := width - 25 - len(d.config.Username) - len(project)
	text := item.Note.Text
	if len(text) > maxTextWidth {
		text = text[:maxTextWidth-3] + "..."
	}
	
	// Format: ▸ username · Jan 02 15:04 · project
	//           note text here...
	line1 := fmt.Sprintf("%s · %s%s", user, timeStr, project)
	line2 := textStyle.Render(text)
	
	// Add subtle separator
	separatorStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#333"))
	
	separator := ""
	if index < len(m.Items())-1 {
		separator = "\n" + separatorStyle.Render(strings.Repeat("─", width))
	}
	
	content := lineStyle.Render(prefix + line1 + "\n" + prefix + line2) + separator
	fmt.Fprint(w, content)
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

	taskEdit := textinput.New()
	taskEdit.CharLimit = 100
	taskEdit.Width = 50

	todaySessions, _ := store.GetTodaySessions()
	stats := calculateDailyStats(todaySessions)

	tabs := []Tab{
		{"Current", viewTimer, "⏱"},
		{"History", viewHistory, "📜"},
		{"Notes", viewNotes, "📝"},
		{"Settings", viewSettings, "⚙️"},
	}

	vp := viewport.New(80, 20)
	vp.Style = lipgloss.NewStyle().
		BorderStyle(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("62"))

	// Initialize notes list with custom styling
	notesList := list.New([]list.Item{}, noteDelegate{config: cfg}, 80, 20)
	notesList.Title = "📝 All Notes"
	notesList.SetShowStatusBar(true)  // Show scroll progress
	notesList.SetFilteringEnabled(false)
	notesList.SetShowHelp(true)  // Show keyboard shortcuts
	
	// Custom key bindings
	notesList.KeyMap.CursorUp.SetKeys("up", "k")
	notesList.KeyMap.CursorDown.SetKeys("down", "j")
	notesList.KeyMap.GoToStart.SetKeys("g", "home")
	notesList.KeyMap.GoToEnd.SetKeys("G", "end")
	notesList.KeyMap.PrevPage.SetKeys("pgup", "b")
	notesList.KeyMap.NextPage.SetKeys("pgdown", "f")
	
	// Styling
	notesList.Styles.Title = lipgloss.NewStyle().
		Background(lipgloss.Color(cfg.Theme.Primary)).
		Foreground(lipgloss.Color("#000")).
		Bold(true).
		Padding(0, 2).
		MarginBottom(1)
		
	notesList.Styles.StatusBar = lipgloss.NewStyle().
		Foreground(lipgloss.AdaptiveColor{Light: "#343433", Dark: "#C1C6B2"}).
		Background(lipgloss.AdaptiveColor{Light: "#D9DCCF", Dark: "#353533"})
		
	notesList.Styles.PaginationStyle = lipgloss.NewStyle().
		Foreground(lipgloss.Color("#666"))
		
	notesList.Styles.HelpStyle = lipgloss.NewStyle().
		Foreground(lipgloss.Color("#666")).
		MarginTop(1)

	return Model{
		config:     cfg,
		session:    session,
		storage:    store,
		startTime:  time.Now(),
		noteInput:  ti,
		taskEdit:   taskEdit,
		todayStats: stats,
		lastTick:   time.Now(),
		focused:    focusNone,
		tabs:       tabs,
		activeTab:  0,
		mode:       viewTimer,
		viewport:   vp,
		notesList:  notesList,
		ready:      false,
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
		
		// Setup viewport for scrollable content
		headerHeight := 3 // tabs
		footerHeight := 2 // controls
		availableHeight := msg.Height - headerHeight - footerHeight
		
		m.viewport = viewport.New(msg.Width-4, availableHeight-4)
		m.viewport.Style = lipgloss.NewStyle().
			BorderStyle(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("62"))
			
		// Update notes list size
		m.notesList.SetWidth(msg.Width - 4)
		m.notesList.SetHeight(availableHeight - 2)
		
		if !m.ready {
			m.ready = true
		}

	case tea.KeyMsg:
		// Tab navigation works in all modes
		switch msg.Type {
		case tea.KeyTab:
			m.activeTab = (m.activeTab + 1) % len(m.tabs)
			m.mode = m.tabs[m.activeTab].Mode
			m.focused = focusNone
			if m.mode == viewHistory {
				m.loadHistory()
			} else if m.mode == viewNotes {
				m.loadAllNotes()
				m.refreshNotesViewport()
			}
			return m, nil
			
		case tea.KeyShiftTab:
			m.activeTab = (m.activeTab - 1 + len(m.tabs)) % len(m.tabs)
			m.mode = m.tabs[m.activeTab].Mode
			m.focused = focusNone
			if m.mode == viewHistory {
				m.loadHistory()
			} else if m.mode == viewNotes {
				m.loadAllNotes()
				m.refreshNotesViewport()
			}
			return m, nil
		}

		// Mode-specific keyboard handling
		switch m.mode {
		case viewHistory:
			return m.handleHistoryKeys(msg, cmds)
		case viewNotes:
			return m.handleNotesKeys(msg, cmds)
		case viewSettings:
			return m.handleSettingsKeys(msg, cmds)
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
			} else if m.focused == focusTaskEdit {
				m.focused = focusNone
				m.taskEdit.Blur()
			}
			
		case tea.KeyEnter:
			if m.focused == focusNoteInput && m.noteInput.Value() != "" {
				note := storage.Note{
					Time: time.Now(),
					Text: m.noteInput.Value(),
				}
				m.session.Notes = append(m.session.Notes, note)
				m.noteInput.SetValue("")
			} else if m.focused == focusTaskEdit {
				// Update task from edit
				parts := strings.SplitN(m.taskEdit.Value(), "/", 2)
				if len(parts) == 2 {
					m.session.Project = parts[0]
					m.session.Task = parts[1]
				} else {
					m.session.Task = m.taskEdit.Value()
					m.session.Project = ""
				}
				m.focused = focusNone
				m.taskEdit.Blur()
			}
			
		default:
			// If focused on an input, pass everything to it
			if m.focused == focusNoteInput {
				var cmd tea.Cmd
				m.noteInput, cmd = m.noteInput.Update(msg)
				if cmd != nil {
					cmds = append(cmds, cmd)
				}
				return m, tea.Batch(cmds...)
			} else if m.focused == focusTaskEdit {
				var cmd tea.Cmd
				m.taskEdit, cmd = m.taskEdit.Update(msg)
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
				
			case " ", "s", "S":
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
				
			case "e", "E":
				// Edit task
				m.focused = focusTaskEdit
				m.taskEdit.Focus()
				if m.session.Project != "" {
					m.taskEdit.SetValue(fmt.Sprintf("%s/%s", m.session.Project, m.session.Task))
				} else {
					m.taskEdit.SetValue(m.session.Task)
				}
				
			case "1", "2", "3", "4":
				// Number keys for quick tab switching
				tabIndex, _ := strconv.Atoi(msg.String())
				if tabIndex > 0 && tabIndex <= len(m.tabs) {
					m.activeTab = tabIndex - 1
					m.mode = m.tabs[m.activeTab].Mode
					m.focused = focusNone
					if m.mode == viewHistory {
						m.loadHistory()
					} else if m.mode == viewNotes {
						m.loadAllNotes()
						m.refreshNotesViewport()
					}
				}
				
			default:
				// Any other key focuses the note input
				m.focused = focusNoteInput
				m.noteInput.Focus()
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
	
	default:
		// Pass other messages to appropriate components
		if m.mode == viewNotes {
			var cmd tea.Cmd
			m.notesList, cmd = m.notesList.Update(msg)
			if cmd != nil {
				cmds = append(cmds, cmd)
			}
		} else if m.mode == viewHistory {
			var cmd tea.Cmd
			m.viewport, cmd = m.viewport.Update(msg)
			if cmd != nil {
				cmds = append(cmds, cmd)
			}
		}
	}

	return m, tea.Batch(cmds...)
}

func (m Model) handleHistoryKeys(msg tea.KeyMsg, cmds []tea.Cmd) (tea.Model, tea.Cmd) {
	oldIndex := m.historyIndex
	
	switch msg.String() {
	case "q", "Q", "esc":
		m.session.EndTime = time.Now()
		m.session.Duration = m.elapsed
		return m, tea.Quit
		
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
			m.activeTab = 0 // Switch to Current tab
		}
	}
	
	// Update viewport position if selection changed
	if oldIndex != m.historyIndex {
		// Force a redraw by updating content
		m.mode = viewHistory // This will trigger viewHistory to be called again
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

	// Render tabs at the top
	tabs := m.renderTabs()
	
	// Render content based on current mode
	var content string
	switch m.mode {
	case viewTimer:
		content = m.viewTimer()
	case viewHistory:
		content = m.viewHistory()
	case viewNotes:
		content = m.viewNotes()
	case viewSettings:
		content = m.viewSettings()
	}
	
	// Combine tabs and content
	return lipgloss.JoinVertical(lipgloss.Left, tabs, content)
}

func (m Model) renderTabs() string {
	tabStyle := lipgloss.NewStyle().
		Padding(0, 2).
		MarginRight(1)
		
	activeTabStyle := tabStyle.Copy().
		Background(lipgloss.Color(m.config.Theme.Primary)).
		Foreground(lipgloss.Color("#000")).
		Bold(true)
		
	inactiveTabStyle := tabStyle.Copy().
		Background(lipgloss.Color("#333")).
		Foreground(lipgloss.Color("#888"))
	
	var tabs []string
	for i, tab := range m.tabs {
		label := fmt.Sprintf("%s %s", tab.Icon, tab.Name)
		if i == m.activeTab {
			tabs = append(tabs, activeTabStyle.Render(label))
		} else {
			tabs = append(tabs, inactiveTabStyle.Render(label))
		}
	}
	
	tabBar := lipgloss.JoinHorizontal(lipgloss.Top, tabs...)
	
	// Add hint
	hintStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#666")).
		MarginLeft(2)
	
	hint := hintStyle.Render("Tab/1-4: Switch tabs")
	
	// Create a full-width bar with tabs on left and hint on right
	fullBar := lipgloss.NewStyle().
		Width(m.width).
		Render(lipgloss.JoinHorizontal(lipgloss.Top, tabBar, hint))
		
	return fullBar + "\n"
}

func (m Model) viewTimer() string {
	if m.focused == focusTaskEdit {
		return m.viewTaskEdit()
	}

	// Timer display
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

	// Styles
	timerStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color(m.config.Theme.Primary)).
		Bold(true).
		Align(lipgloss.Center)

	// Task display - make it clickable
	var taskDisplay string
	if m.session.Project != "" {
		taskDisplay = fmt.Sprintf("%s / %s", m.session.Project, m.session.Task)
	} else {
		taskDisplay = m.session.Task
	}
	if taskDisplay == "" {
		taskDisplay = "Click to set task..."
	}
	
	taskStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color(m.config.Theme.Secondary)).
		Border(lipgloss.NormalBorder()).
		BorderForeground(lipgloss.Color("#333")).
		Padding(0, 2).
		MarginBottom(2)
	
	taskHintStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#666")).
		Italic(true)

	// Status display - make it clickable
	var status string
	var statusIcon string
	if m.paused {
		status = "PAUSED"
		statusIcon = "⏸"
	} else if m.pomodoroMode {
		status = "POMODORO"
		statusIcon = "🍅"
	} else {
		status = "RUNNING"
		statusIcon = "▶"
	}
	
	statusStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#fff")).
		Background(lipgloss.Color(m.config.Theme.Success)).
		Padding(0, 2).
		Bold(true).
		MarginTop(1)
		
	if m.paused {
		statusStyle = statusStyle.Background(lipgloss.Color(m.config.Theme.Warning))
	}

	// Build timer content with proper centering
	taskBox := lipgloss.NewStyle().
		Width(54).
		Align(lipgloss.Center).
		Render(taskStyle.Render(taskDisplay) + "\n" + taskHintStyle.Render("Press 'e' to edit"))
		
	timeBox := lipgloss.NewStyle().
		Width(54).
		Align(lipgloss.Center).
		Render(timerStyle.Render(timeDisplay))
		
	statusBox := lipgloss.NewStyle().
		Width(54).
		Align(lipgloss.Center).
		Render(statusStyle.Render(fmt.Sprintf("%s %s", statusIcon, status)) + "\n" + taskHintStyle.Render("Press Space to toggle"))
	
	timerContent := lipgloss.JoinVertical(lipgloss.Center,
		taskBox,
		timeBox,
		statusBox,
	)

	// Main timer box - fixed width and centered
	timerBoxStyle := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(m.config.Theme.Primary)).
		Padding(1, 3).
		Width(60).  // Fixed width instead of full width
		MarginBottom(2)

	// Note input
	borderColor := "#444"
	if m.focused == focusNoteInput {
		borderColor = m.config.Theme.Secondary
		m.noteInput.Placeholder = "Type your note..."
	} else {
		m.noteInput.Placeholder = "Press any key to start typing a note..."
	}
	m.noteInput.Width = 56  // Account for padding in the box
	
	inputBoxStyle := lipgloss.NewStyle().
		Border(lipgloss.NormalBorder()).
		BorderForeground(lipgloss.Color(borderColor)).
		Padding(0, 1).
		Width(60).  // Match timer box width
		MarginBottom(2)

	// Compose the view
	timeline := m.renderTimeline()
	notes := m.renderNotes()
	controls := m.renderControls()

	content := lipgloss.JoinVertical(lipgloss.Center,
		timerBoxStyle.Render(timerContent),
		inputBoxStyle.Render(m.noteInput.View()),
		notes,
		"",
		timeline,
		"",
		controls,
	)

	// Adjust height for tabs
	availableHeight := m.height - 3 // Account for tab bar
	return lipgloss.Place(m.width, availableHeight, lipgloss.Center, lipgloss.Center, content)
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
		Width(60)  // Match other boxes

	noteHeaderStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color(m.config.Theme.Primary)).
		Bold(true)

	noteTimeStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#666"))

	noteTextStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#fff")).
		Width(54)  // Account for padding and borders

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
	
	return controlStyle.Render("Space/S: Toggle  •  E: Edit task  •  P: Pomodoro  •  Q: Quit  •  Any key: Type note")
}

func (m *Model) viewHistory() string {
	if !m.ready {
		return "\n  Loading..."
	}

	titleStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color(m.config.Theme.Primary)).
		Bold(true).
		MarginBottom(2)

	if len(m.history) == 0 {
		return lipgloss.Place(m.width, m.height-3, lipgloss.Center, lipgloss.Center,
			titleStyle.Render("No sessions found"))
	}

	// Build content for viewport
	selectedStyle := lipgloss.NewStyle().
		Background(lipgloss.Color(m.config.Theme.Primary)).
		Foreground(lipgloss.Color("#000")).
		Width(min(m.viewport.Width-4, 100))

	normalStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#ccc")).
		Width(min(m.viewport.Width-4, 100))

	var items []string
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

	// Set viewport content
	m.viewport.SetContent(strings.Join(items, "\n"))

	// Make sure selected item is visible
	if m.historyIndex < m.viewport.YOffset {
		m.viewport.SetYOffset(m.historyIndex)
	} else if m.historyIndex >= m.viewport.YOffset+m.viewport.Height {
		m.viewport.SetYOffset(m.historyIndex - m.viewport.Height + 1)
	}

	// Create the full view
	header := titleStyle.Render(fmt.Sprintf("📜 Session History (%d)", len(m.history)))
	
	footerStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#666")).
		MarginTop(1).
		Align(lipgloss.Center)
	
	footer := footerStyle.Render("↑/k: Up  •  ↓/j: Down  •  R: Resume  •  Tab: Switch tabs")

	content := lipgloss.JoinVertical(
		lipgloss.Left,
		header,
		"",
		m.viewport.View(),
		footer,
	)

	return content
}

func (m Model) viewTaskEdit() string {
	editStyle := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(m.config.Theme.Primary)).
		Padding(2, 4).
		Width(min(m.width-20, 60))
		
	titleStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color(m.config.Theme.Primary)).
		Bold(true).
		MarginBottom(2)
		
	m.taskEdit.Width = min(m.width-30, 50)
	
	content := lipgloss.JoinVertical(lipgloss.Center,
		titleStyle.Render("Edit Task"),
		m.taskEdit.View(),
		"",
		"Enter: Save  •  ESC: Cancel",
	)
	
	return lipgloss.Place(m.width, m.height-3, lipgloss.Center, lipgloss.Center,
		editStyle.Render(content))
}

func (m *Model) loadAllNotes() {
	sessions, _ := m.storage.LoadSessions()
	m.allNotes = []NoteWithSession{}
	
	for _, session := range sessions {
		for _, note := range session.Notes {
			m.allNotes = append(m.allNotes, NoteWithSession{
				Note:      note,
				Session:   session,
				Timestamp: note.Time,
			})
		}
	}
	
	// Sort by timestamp, newest first
	for i, j := 0, len(m.allNotes)-1; i < j; i, j = i+1, j-1 {
		m.allNotes[i], m.allNotes[j] = m.allNotes[j], m.allNotes[i]
	}
}

func (m *Model) refreshNotesViewport() {
	// Convert notes to list items
	items := make([]list.Item, len(m.allNotes))
	for i, note := range m.allNotes {
		items[i] = note
	}
	
	m.notesList.SetItems(items)
	m.notesList.Title = fmt.Sprintf("📝 All Notes (%d)", len(m.allNotes))
	
	// The help is shown automatically based on the KeyMap
}

func (m *Model) viewNotes() string {
	if !m.ready {
		return "\n  Loading..."
	}
	
	if len(m.allNotes) == 0 {
		titleStyle := lipgloss.NewStyle().
			Foreground(lipgloss.Color(m.config.Theme.Primary)).
			Bold(true)
		return lipgloss.Place(m.width, m.height-3, lipgloss.Center, lipgloss.Center,
			titleStyle.Render("No notes yet. Start a timer and add some notes!"))
	}
	
	return m.notesList.View()
}

func (m Model) viewSettings() string {
	titleStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color(m.config.Theme.Primary)).
		Bold(true).
		MarginBottom(2)
		
	settingStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#ccc")).
		MarginBottom(1)
		
	labelStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color(m.config.Theme.Secondary)).
		Width(20)
		
	content := []string{
		titleStyle.Render("⚙️  Settings"),
		"",
		settingStyle.Render(labelStyle.Render("Username:") + m.config.Username),
		settingStyle.Render(labelStyle.Render("Pomodoro:") + fmt.Sprintf("%d minutes", m.config.PomodoroMinutes)),
		settingStyle.Render(labelStyle.Render("Break:") + fmt.Sprintf("%d minutes", m.config.BreakMinutes)),
		settingStyle.Render(labelStyle.Render("Daily Goal:") + formatDuration(m.config.DailyGoal)),
		settingStyle.Render(labelStyle.Render("Data Directory:") + m.config.DataDir),
		"",
		"",
		"Edit settings in: " + m.config.DataDir + "/config.json",
	}
	
	return lipgloss.Place(m.width, m.height-3, lipgloss.Center, lipgloss.Center,
		strings.Join(content, "\n"))
}

func (m Model) handleNotesKeys(msg tea.KeyMsg, cmds []tea.Cmd) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q", "Q":
		m.session.EndTime = time.Now()
		m.session.Duration = m.elapsed
		return m, tea.Quit
	}
	
	// Let the list handle its own keyboard navigation
	var cmd tea.Cmd
	m.notesList, cmd = m.notesList.Update(msg)
	if cmd != nil {
		cmds = append(cmds, cmd)
	}
	
	return m, tea.Batch(cmds...)
}

func (m Model) handleSettingsKeys(msg tea.KeyMsg, cmds []tea.Cmd) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q", "Q":
		m.session.EndTime = time.Now()
		m.session.Duration = m.elapsed
		return m, tea.Quit
	}
	return m, tea.Batch(cmds...)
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