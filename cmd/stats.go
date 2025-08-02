package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
	"zen-timer/internal/storage"
	"zen-timer/internal/stats"
)

var (
	statsToday bool
	statsWeek  bool
	statsMonth bool
)

var statsCmd = &cobra.Command{
	Use:   "stats",
	Short: "Display time tracking statistics",
	Long:  `Display statistics about your time tracking sessions`,
	Run: func(cmd *cobra.Command, args []string) {
		store := storage.New()
		sessions, err := store.LoadSessions()
		if err != nil {
			fmt.Printf("Error loading sessions: %v\n", err)
			return
		}

		s := stats.New(sessions)
		
		if statsToday {
			fmt.Println(s.TodayStats())
		} else if statsWeek {
			fmt.Println(s.WeekStats())
		} else if statsMonth {
			fmt.Println(s.MonthStats())
		} else {
			fmt.Println(s.Summary())
		}
	},
}

func init() {
	statsCmd.Flags().BoolVarP(&statsToday, "today", "t", false, "Show today's statistics")
	statsCmd.Flags().BoolVarP(&statsWeek, "week", "w", false, "Show this week's statistics")
	statsCmd.Flags().BoolVarP(&statsMonth, "month", "m", false, "Show this month's statistics")
}