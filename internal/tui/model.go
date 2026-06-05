package tui

import (
	"fmt"
	"io"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/DeprecatedLuar/dredge-cargo/internal/app"
)

type model struct {
	vault         *app.Vault
	entries       []app.ItemEntry
	selected      int
	query         string
	searchMode    bool
	confirmDelete bool
	width         int
	height        int
	status        string
	err           error
	input         textinput.Model
}

type actionDoneMsg struct {
	message string
	err     error
}

type editorExecCommand struct {
	run func() error
}

func (c editorExecCommand) Run() error {
	return c.run()
}

func (editorExecCommand) SetStdin(io.Reader) {}

func (editorExecCommand) SetStdout(io.Writer) {}

func (editorExecCommand) SetStderr(io.Writer) {}

func NewModel(vault *app.Vault) model {
	input := textinput.New()
	input.Prompt = "/ "
	input.Placeholder = "Search"
	input.CharLimit = 256
	input.Width = 20

	return model{
		vault:   vault,
		entries: vault.List(),
		input:   input,
	}
}

func (m model) Init() tea.Cmd {
	return nil
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.input.Width = max(1, msg.Width-4)
		return m, nil
	case actionDoneMsg:
		if msg.err != nil {
			m.err = msg.err
			m.status = msg.err.Error()
			return m, nil
		}
		m.err = nil
		m.status = msg.message
		m.refreshEntries()
		return m, nil
	case tea.KeyMsg:
		return m.updateKey(msg)
	}
	return m, nil
}

func (m model) updateKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.confirmDelete {
		switch msg.String() {
		case "esc":
			m.confirmDelete = false
			m.status = "Delete cancelled"
			return m, nil
		case "y":
			entry, ok := m.selectedEntry()
			if !ok {
				m.confirmDelete = false
				m.status = "No item selected"
				return m, nil
			}
			m.confirmDelete = false
			return m, m.actionCommand(
				fmt.Sprintf("Deleted [%s]", entry.ID),
				func() error { return m.vault.Delete(entry.ID) },
			)
		}
		return m, nil
	}

	if m.searchMode {
		switch msg.String() {
		case "esc":
			m.searchMode = false
			m.input.Blur()
			return m, nil
		case "ctrl+c":
			return m, tea.Quit
		case "ctrl+u":
			m.input.SetValue("")
			m.query = ""
			m.entries = m.vault.List()
			m.clampSelection()
			return m, nil
		case "up", "ctrl+p":
			m.moveSelection(-1)
			return m, nil
		case "down", "ctrl+n":
			m.moveSelection(1)
			return m, nil
		case "enter", "ctrl+e":
			return m.editSelected()
		case "ctrl+a":
			return m, m.editorCommand("Item added", m.vault.AddViaEditor)
		case "ctrl+d":
			return m.startDeleteConfirmation()
		}

		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		m.query = m.input.Value()
		m.entries = searchEntries(m.vault, m.query)
		m.clampSelection()
		return m, cmd
	}

	switch msg.String() {
	case "/":
		m.searchMode = true
		m.input.Focus()
		return m, nil
	case "up", "k":
		m.moveSelection(-1)
		return m, nil
	case "down", "j":
		m.moveSelection(1)
		return m, nil
	case "enter", "ctrl+e":
		return m.editSelected()
	case "ctrl+a":
		return m, m.editorCommand("Item added", m.vault.AddViaEditor)
	case "ctrl+d":
		return m.startDeleteConfirmation()
	case "q", "ctrl+c":
		return m, tea.Quit
	}

	return m, nil
}

func (m *model) moveSelection(delta int) {
	if len(m.entries) == 0 {
		m.selected = 0
		return
	}
	m.selected += delta
	m.clampSelection()
}

func (m *model) clampSelection() {
	if len(m.entries) == 0 {
		m.selected = 0
		return
	}
	if m.selected < 0 {
		m.selected = 0
	}
	if m.selected >= len(m.entries) {
		m.selected = len(m.entries) - 1
	}
}

func (m model) selectedEntry() (app.ItemEntry, bool) {
	if len(m.entries) == 0 || m.selected < 0 || m.selected >= len(m.entries) {
		return app.ItemEntry{}, false
	}
	return m.entries[m.selected], true
}

func (m model) editSelected() (tea.Model, tea.Cmd) {
	entry, ok := m.selectedEntry()
	if !ok {
		m.status = "No item selected"
		return m, nil
	}
	return m, m.editorCommand(
		fmt.Sprintf("Edited [%s]", entry.ID),
		func() error { return m.vault.EditViaEditor(entry.ID) },
	)
}

func (m model) startDeleteConfirmation() (tea.Model, tea.Cmd) {
	entry, ok := m.selectedEntry()
	if !ok {
		m.status = "No item selected"
		return m, nil
	}
	m.confirmDelete = true
	m.status = fmt.Sprintf("Delete %s? y/esc", entry.ID)
	return m, nil
}

func (m model) editorCommand(message string, fn func() error) tea.Cmd {
	return tea.Exec(editorExecCommand{run: fn}, func(err error) tea.Msg {
		return actionDoneMsg{message: message, err: err}
	})
}

func (m model) actionCommand(message string, fn func() error) tea.Cmd {
	return func() tea.Msg {
		return actionDoneMsg{message: message, err: fn()}
	}
}

func (m *model) refreshEntries() {
	m.entries = m.vault.List()
	if m.query != "" {
		m.entries = searchEntries(m.vault, m.query)
	}
	m.clampSelection()
}

func searchEntries(vault *app.Vault, query string) []app.ItemEntry {
	if strings.TrimSpace(query) == "" {
		return vault.List()
	}

	results := vault.Search(query)
	entries := make([]app.ItemEntry, 0, len(results))
	for _, result := range results {
		entries = append(entries, app.ItemEntry{ID: result.ID, Item: result.Item})
	}
	return entries
}
