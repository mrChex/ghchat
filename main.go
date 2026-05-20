package main

import (
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/mrchex/ghchat/internal/github/ghcli"
	"github.com/mrchex/ghchat/internal/ui"
)

func main() {
	client, err := ghcli.New()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		fmt.Fprintln(os.Stderr, "Make sure `gh` CLI is installed and you are logged in (`gh auth login`).")
		os.Exit(1)
	}

	p := tea.NewProgram(
		ui.New(client),
		tea.WithAltScreen(),
	)
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}
