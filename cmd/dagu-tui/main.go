package main

import (
	"errors"
	"flag"
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/nahiyan/dagu-tui/internal/config"
	"github.com/nahiyan/dagu-tui/internal/dagu"
	"github.com/nahiyan/dagu-tui/internal/tui"
)

func main() {
	cfg, err := config.Load(os.Args[1:])
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return
		}
		fmt.Fprintln(os.Stderr, "dagu-tui:", err)
		os.Exit(2)
	}
	program := tea.NewProgram(tui.New(dagu.NewClient(cfg), cfg), tea.WithAltScreen())
	if _, err := program.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "dagu-tui:", err)
		os.Exit(1)
	}
}
