package cmd

import (
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"zen-timer/internal/config"
	"zen-timer/internal/timer"
)

var rootCmd = &cobra.Command{
	Use:   "timer [project/]task",
	Short: "A beautiful terminal timer with pomodoro support",
	Long:  `Zen Timer - A beautiful terminal timer for tracking your work sessions`,
	Args:  cobra.ArbitraryArgs,
	Run: func(cmd *cobra.Command, args []string) {
		cfg := config.Load()
		
		var project, task string
		if len(args) > 0 {
			input := strings.Join(args, " ")
			parts := strings.SplitN(input, "/", 2)
			if len(parts) == 2 {
				project = parts[0]
				task = parts[1]
			} else {
				task = input
			}
		}
		
		t := timer.New(cfg, project, task)
		if err := t.Start(); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
	},
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

func init() {
	rootCmd.AddCommand(statsCmd)
}