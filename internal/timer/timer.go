package timer

import (
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"zen-timer/internal/config"
	"zen-timer/internal/storage"
	"zen-timer/internal/ui"
)

type Timer struct {
	config  *config.Config
	project string
	task    string
	storage *storage.Storage
}

func New(cfg *config.Config, project, task string) *Timer {
	return &Timer{
		config:  cfg,
		project: project,
		task:    task,
		storage: storage.New(),
	}
}

func (t *Timer) Start() error {
	session := &storage.Session{
		ID:        generateID(),
		Project:   t.project,
		Task:      t.task,
		StartTime: time.Now(),
		Notes:     []storage.Note{},
	}

	m := ui.NewModel(t.config, session, t.storage)
	p := tea.NewProgram(m, tea.WithAltScreen())
	
	finalModel, err := p.Run()
	if err != nil {
		return err
	}

	finalSession := finalModel.(ui.Model).GetSession()
	if finalSession.Duration > 0 {
		return t.storage.SaveSession(finalSession)
	}
	
	return nil
}

func generateID() string {
	return time.Now().Format("20060102-150405")
}