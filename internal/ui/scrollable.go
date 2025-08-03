package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// ScrollableContainer creates a scrollable view with proper bounds
type ScrollableContainer struct {
	viewport viewport.Model
	width    int
	height   int
	title    string
	ready    bool
}

func NewScrollableContainer(width, height int, title string) *ScrollableContainer {
	vp := viewport.New(width, height)
	vp.Style = lipgloss.NewStyle().
		BorderStyle(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("62"))
	
	return &ScrollableContainer{
		viewport: vp,
		width:    width,
		height:   height,
		title:    title,
		ready:    false,
	}
}

func (s *ScrollableContainer) Update(msg tea.Msg) (*ScrollableContainer, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		s.width = msg.Width
		s.height = msg.Height - 5 // Account for header/footer
		s.viewport.Width = s.width - 4
		s.viewport.Height = s.height - 4
		
		if !s.ready {
			s.ready = true
		}
	}
	
	var cmd tea.Cmd
	s.viewport, cmd = s.viewport.Update(msg)
	return s, cmd
}

func (s *ScrollableContainer) SetContent(content string) {
	s.viewport.SetContent(content)
}

func (s *ScrollableContainer) View() string {
	if !s.ready {
		return "\n  Initializing..."
	}
	
	// Title bar
	titleStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("229")).
		MarginBottom(1)
	
	// Scroll indicator
	scrollInfo := lipgloss.NewStyle().
		Foreground(lipgloss.Color("240")).
		Render(fmt.Sprintf("%3.f%%", s.viewport.ScrollPercent()*100))
	
	// Header with title and scroll percentage
	header := lipgloss.JoinHorizontal(
		lipgloss.Top,
		titleStyle.Render(s.title),
		strings.Repeat(" ", max(0, s.width-len(s.title)-10)),
		scrollInfo,
	)
	
	// Footer with instructions
	footerStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("241")).
		MarginTop(1)
	
	var footer string
	if s.viewport.TotalLineCount() > s.viewport.Height {
		footer = footerStyle.Render("↑/k: up • ↓/j: down • PgUp/PgDn: page")
	}
	
	return lipgloss.JoinVertical(
		lipgloss.Left,
		header,
		s.viewport.View(),
		footer,
	)
}

// FlexBox creates a flexible layout container
type FlexBox struct {
	direction FlexDirection
	items     []FlexItem
	width     int
	height    int
	gap       int
}

type FlexDirection int

const (
	FlexRow FlexDirection = iota
	FlexColumn
)

type FlexItem struct {
	Content string
	Flex    float64 // 0 = fixed size, >0 = flexible
	MinSize int
	MaxSize int
}

func NewFlexBox(direction FlexDirection, gap int) *FlexBox {
	return &FlexBox{
		direction: direction,
		gap:       gap,
		items:     []FlexItem{},
	}
}

func (f *FlexBox) Add(content string, flex float64) {
	f.items = append(f.items, FlexItem{
		Content: content,
		Flex:    flex,
	})
}

func (f *FlexBox) AddWithConstraints(content string, flex float64, minSize, maxSize int) {
	f.items = append(f.items, FlexItem{
		Content: content,
		Flex:    flex,
		MinSize: minSize,
		MaxSize: maxSize,
	})
}

func (f *FlexBox) Render(width, height int) string {
	f.width = width
	f.height = height
	
	if len(f.items) == 0 {
		return ""
	}
	
	// Calculate sizes for each item
	totalFlex := 0.0
	fixedSize := 0
	gaps := (len(f.items) - 1) * f.gap
	
	for _, item := range f.items {
		if item.Flex > 0 {
			totalFlex += item.Flex
		} else {
			if f.direction == FlexRow {
				fixedSize += lipgloss.Width(item.Content)
			} else {
				fixedSize += lipgloss.Height(item.Content)
			}
		}
	}
	
	availableSize := 0
	if f.direction == FlexRow {
		availableSize = width - fixedSize - gaps
	} else {
		availableSize = height - fixedSize - gaps
	}
	
	// Render items with calculated sizes
	var rendered []string
	for _, item := range f.items {
		content := item.Content
		
		if item.Flex > 0 && totalFlex > 0 {
			size := int(float64(availableSize) * (item.Flex / totalFlex))
			
			// Apply constraints
			if item.MinSize > 0 && size < item.MinSize {
				size = item.MinSize
			}
			if item.MaxSize > 0 && size > item.MaxSize {
				size = item.MaxSize
			}
			
			// Resize content
			if f.direction == FlexRow {
				content = lipgloss.NewStyle().Width(size).Render(content)
			} else {
				content = lipgloss.NewStyle().Height(size).Render(content)
			}
		}
		
		rendered = append(rendered, content)
	}
	
	// Join with gaps
	if f.direction == FlexRow {
		return lipgloss.JoinHorizontal(lipgloss.Top, rendered...)
	} else {
		return lipgloss.JoinVertical(lipgloss.Left, rendered...)
	}
}