package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"zen-timer/internal/storage"
	"zen-timer/internal/stats"
)

type MCPMessage struct {
	JSONRPC string          `json:"jsonrpc"`
	Method  string          `json:"method"`
	ID      interface{}     `json:"id,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  interface{}     `json:"result,omitempty"`
	Error   *MCPError       `json:"error,omitempty"`
}

type MCPError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type Tool struct {
	Name        string     `json:"name"`
	Description string     `json:"description"`
	InputSchema InputSchema `json:"inputSchema"`
}

type InputSchema struct {
	Type       string              `json:"type"`
	Properties map[string]Property `json:"properties"`
	Required   []string            `json:"required,omitempty"`
}

type Property struct {
	Type        string `json:"type"`
	Description string `json:"description"`
}

type Server struct {
	storage *storage.Storage
	reader  *bufio.Reader
	writer  *bufio.Writer
}

func NewServer() *Server {
	return &Server{
		storage: storage.New(),
		reader:  bufio.NewReader(os.Stdin),
		writer:  bufio.NewWriter(os.Stdout),
	}
}

func (s *Server) Run() {
	for {
		line, err := s.reader.ReadBytes('\n')
		if err != nil {
			return
		}

		var msg MCPMessage
		if err := json.Unmarshal(line, &msg); err != nil {
			continue
		}

		response := s.handleMessage(msg)
		responseBytes, _ := json.Marshal(response)
		s.writer.Write(responseBytes)
		s.writer.WriteByte('\n')
		s.writer.Flush()
	}
}

func (s *Server) handleMessage(msg MCPMessage) MCPMessage {
	switch msg.Method {
	case "initialize":
		return s.handleInitialize(msg)
	case "tools/list":
		return s.handleToolsList(msg)
	case "tools/call":
		return s.handleToolCall(msg)
	default:
		return MCPMessage{
			JSONRPC: "2.0",
			ID:      msg.ID,
			Error: &MCPError{
				Code:    -32601,
				Message: "Method not found",
			},
		}
	}
}

func (s *Server) handleInitialize(msg MCPMessage) MCPMessage {
	return MCPMessage{
		JSONRPC: "2.0",
		ID:      msg.ID,
		Result: map[string]interface{}{
			"protocolVersion": "0.1.0",
			"capabilities": map[string]interface{}{
				"tools": map[string]interface{}{},
			},
			"serverInfo": map[string]interface{}{
				"name":    "zen-timer-mcp",
				"version": "1.0.0",
			},
		},
	}
}

func (s *Server) handleToolsList(msg MCPMessage) MCPMessage {
	tools := []Tool{
		{
			Name:        "get_sessions",
			Description: "Get timer sessions with optional filters",
			InputSchema: InputSchema{
				Type: "object",
				Properties: map[string]Property{
					"date": {
						Type:        "string",
						Description: "Filter by date (YYYY-MM-DD)",
					},
					"project": {
						Type:        "string",
						Description: "Filter by project name",
					},
					"limit": {
						Type:        "number",
						Description: "Limit number of results",
					},
				},
			},
		},
		{
			Name:        "get_stats",
			Description: "Get time tracking statistics",
			InputSchema: InputSchema{
				Type: "object",
				Properties: map[string]Property{
					"period": {
						Type:        "string",
						Description: "Period for stats: today, week, month, or all",
					},
				},
				Required: []string{"period"},
			},
		},
		{
			Name:        "search_notes",
			Description: "Search through session notes",
			InputSchema: InputSchema{
				Type: "object",
				Properties: map[string]Property{
					"query": {
						Type:        "string",
						Description: "Search query for notes",
					},
				},
				Required: []string{"query"},
			},
		},
	}

	return MCPMessage{
		JSONRPC: "2.0",
		ID:      msg.ID,
		Result: map[string]interface{}{
			"tools": tools,
		},
	}
}

func (s *Server) handleToolCall(msg MCPMessage) MCPMessage {
	var params struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	json.Unmarshal(msg.Params, &params)

	switch params.Name {
	case "get_sessions":
		return s.handleGetSessions(msg, params.Arguments)
	case "get_stats":
		return s.handleGetStats(msg, params.Arguments)
	case "search_notes":
		return s.handleSearchNotes(msg, params.Arguments)
	default:
		return MCPMessage{
			JSONRPC: "2.0",
			ID:      msg.ID,
			Error: &MCPError{
				Code:    -32602,
				Message: "Unknown tool",
			},
		}
	}
}

func (s *Server) handleGetSessions(msg MCPMessage, args json.RawMessage) MCPMessage {
	var params struct {
		Date    string `json:"date"`
		Project string `json:"project"`
		Limit   int    `json:"limit"`
	}
	json.Unmarshal(args, &params)

	sessions, _ := s.storage.LoadSessions()
	
	// Filter sessions
	var filtered []*storage.Session
	for _, session := range sessions {
		if params.Date != "" && session.StartTime.Format("2006-01-02") != params.Date {
			continue
		}
		if params.Project != "" && session.Project != params.Project {
			continue
		}
		filtered = append(filtered, session)
	}

	// Apply limit
	if params.Limit > 0 && len(filtered) > params.Limit {
		filtered = filtered[len(filtered)-params.Limit:]
	}

	return MCPMessage{
		JSONRPC: "2.0",
		ID:      msg.ID,
		Result: map[string]interface{}{
			"content": []map[string]interface{}{
				{
					"type": "text",
					"text": formatSessions(filtered),
				},
			},
		},
	}
}

func (s *Server) handleGetStats(msg MCPMessage, args json.RawMessage) MCPMessage {
	var params struct {
		Period string `json:"period"`
	}
	json.Unmarshal(args, &params)

	sessions, _ := s.storage.LoadSessions()
	st := stats.New(sessions)

	var result string
	switch params.Period {
	case "today":
		result = st.TodayStats()
	case "week":
		result = st.WeekStats()
	case "month":
		result = st.MonthStats()
	default:
		result = st.Summary()
	}

	return MCPMessage{
		JSONRPC: "2.0",
		ID:      msg.ID,
		Result: map[string]interface{}{
			"content": []map[string]interface{}{
				{
					"type": "text",
					"text": result,
				},
			},
		},
	}
}

func (s *Server) handleSearchNotes(msg MCPMessage, args json.RawMessage) MCPMessage {
	var params struct {
		Query string `json:"query"`
	}
	json.Unmarshal(args, &params)

	sessions, _ := s.storage.LoadSessions()
	
	var results []string
	for _, session := range sessions {
		for _, note := range session.Notes {
			if containsIgnoreCase(note.Text, params.Query) {
				results = append(results, fmt.Sprintf("[%s] %s/%s: %s",
					session.StartTime.Format("2006-01-02 15:04"),
					session.Project,
					session.Task,
					note.Text,
				))
			}
		}
	}

	return MCPMessage{
		JSONRPC: "2.0",
		ID:      msg.ID,
		Result: map[string]interface{}{
			"content": []map[string]interface{}{
				{
					"type": "text",
					"text": fmt.Sprintf("Found %d notes matching '%s':\n\n%s", 
						len(results), params.Query, formatResults(results)),
				},
			},
		},
	}
}

func formatSessions(sessions []*storage.Session) string {
	if len(sessions) == 0 {
		return "No sessions found"
	}

	result := fmt.Sprintf("Found %d sessions:\n\n", len(sessions))
	for _, session := range sessions {
		result += fmt.Sprintf("- %s | %s/%s | %s",
			session.StartTime.Format("2006-01-02 15:04"),
			session.Project,
			session.Task,
			formatDuration(session.Duration),
		)
		if len(session.Notes) > 0 {
			result += fmt.Sprintf(" | %d notes", len(session.Notes))
		}
		result += "\n"
	}
	return result
}

func formatResults(results []string) string {
	if len(results) == 0 {
		return "No matching notes found"
	}
	output := ""
	for _, r := range results {
		output += r + "\n"
	}
	return output
}

func formatDuration(d time.Duration) string {
	hours := int(d.Hours())
	minutes := int(d.Minutes()) % 60
	if hours > 0 {
		return fmt.Sprintf("%dh %dm", hours, minutes)
	}
	return fmt.Sprintf("%dm", minutes)
}

func containsIgnoreCase(s, substr string) bool {
	return strings.Contains(strings.ToLower(s), strings.ToLower(substr))
}

func main() {
	server := NewServer()
	server.Run()
}