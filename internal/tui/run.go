package tui

import (
	tea "github.com/charmbracelet/bubbletea"

	"github.com/DeprecatedLuar/dredge-cargo/internal/app"
)

func Run() error {
	vault, err := app.LoadVault()
	if err != nil {
		return err
	}

	_, err = tea.NewProgram(NewModel(vault), tea.WithAltScreen()).Run()
	return err
}
