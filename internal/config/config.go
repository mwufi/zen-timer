package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

type Config struct {
	DataDir         string        `json:"data_dir"`
	PomodoroMinutes int           `json:"pomodoro_minutes"`
	BreakMinutes    int           `json:"break_minutes"`
	Theme           Theme         `json:"theme"`
	DailyGoal       time.Duration `json:"daily_goal"`
	Username        string        `json:"username"`
}

type Theme struct {
	Primary   string `json:"primary"`
	Secondary string `json:"secondary"`
	Success   string `json:"success"`
	Warning   string `json:"warning"`
	Error     string `json:"error"`
}

func defaultConfig() *Config {
	homeDir, _ := os.UserHomeDir()
	username := os.Getenv("USER")
	if username == "" {
		username = "User"
	}
	return &Config{
		DataDir:         filepath.Join(homeDir, ".zen-timer"),
		PomodoroMinutes: 25,
		BreakMinutes:    5,
		Theme: Theme{
			Primary:   "#FF6B6B",
			Secondary: "#4ECDC4",
			Success:   "#95E1D3",
			Warning:   "#F4A261",
			Error:     "#E63946",
		},
		DailyGoal: 8 * time.Hour,
		Username:  username,
	}
}

func Load() *Config {
	cfg := defaultConfig()
	
	homeDir, _ := os.UserHomeDir()
	configPath := filepath.Join(homeDir, ".zen-timer", "config.json")
	
	data, err := os.ReadFile(configPath)
	if err != nil {
		if os.IsNotExist(err) {
			os.MkdirAll(filepath.Dir(configPath), 0755)
			cfg.Save()
		}
		return cfg
	}
	
	json.Unmarshal(data, cfg)
	return cfg
}

func (c *Config) Save() error {
	homeDir, _ := os.UserHomeDir()
	configPath := filepath.Join(homeDir, ".zen-timer", "config.json")
	
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	
	return os.WriteFile(configPath, data, 0644)
}