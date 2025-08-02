package storage

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

type Session struct {
	ID        string        `json:"id"`
	Project   string        `json:"project,omitempty"`
	Task      string        `json:"task"`
	StartTime time.Time     `json:"start_time"`
	EndTime   time.Time     `json:"end_time,omitempty"`
	Duration  time.Duration `json:"duration"`
	Notes     []Note        `json:"notes"`
	Pomodoro  bool          `json:"pomodoro"`
}

type Note struct {
	Time time.Time `json:"time"`
	Text string    `json:"text"`
}

type Storage struct {
	dataDir string
}

func New() *Storage {
	homeDir, _ := os.UserHomeDir()
	dataDir := filepath.Join(homeDir, ".zen-timer", "data")
	os.MkdirAll(dataDir, 0755)
	
	return &Storage{
		dataDir: dataDir,
	}
}

func (s *Storage) SaveSession(session *Session) error {
	filename := filepath.Join(s.dataDir, time.Now().Format("2006-01.jsonl"))
	
	file, err := os.OpenFile(filename, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	defer file.Close()
	
	data, err := json.Marshal(session)
	if err != nil {
		return err
	}
	
	_, err = file.WriteString(string(data) + "\n")
	return err
}

func (s *Storage) LoadSessions() ([]*Session, error) {
	var sessions []*Session
	
	files, err := filepath.Glob(filepath.Join(s.dataDir, "*.jsonl"))
	if err != nil {
		return nil, err
	}
	
	for _, filename := range files {
		file, err := os.Open(filename)
		if err != nil {
			continue
		}
		
		scanner := bufio.NewScanner(file)
		for scanner.Scan() {
			var session Session
			if err := json.Unmarshal(scanner.Bytes(), &session); err == nil {
				sessions = append(sessions, &session)
			}
		}
		file.Close()
	}
	
	return sessions, nil
}

func (s *Storage) GetTodaySessions() ([]*Session, error) {
	today := time.Now().Format("2006-01-02")
	var todaySessions []*Session
	
	sessions, err := s.LoadSessions()
	if err != nil {
		return nil, err
	}
	
	for _, session := range sessions {
		if session.StartTime.Format("2006-01-02") == today {
			todaySessions = append(todaySessions, session)
		}
	}
	
	return todaySessions, nil
}