package tui

import (
	"fmt"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/DeprecatedLuar/dredge-cargo/internal/app"
	"github.com/DeprecatedLuar/dredge-cargo/internal/storage"
)

func TestWindowSizeUpdatesDimensions(t *testing.T) {
	m := NewModel(testVault())
	originalEntries := len(m.entries)

	updated, cmd := m.Update(tea.WindowSizeMsg{Width: 100, Height: 40})
	m = updated.(model)

	if cmd != nil {
		t.Fatalf("WindowSizeMsg cmd = %v, want nil", cmd)
	}
	if m.width != 100 || m.height != 40 {
		t.Fatalf("dimensions = %dx%d, want 100x40", m.width, m.height)
	}
	if m.input.Width != 96 {
		t.Fatalf("input width = %d, want 96", m.input.Width)
	}
	if len(m.entries) != originalEntries {
		t.Fatalf("resize changed entries len = %d, want %d", len(m.entries), originalEntries)
	}
}

func TestSlashEntersSearchModeAndLiveSearchFilters(t *testing.T) {
	m := NewModel(testVault())

	updated, cmd := m.Update(keyRune('/'))
	m = updated.(model)
	if cmd != nil {
		t.Fatalf("slash cmd = %v, want nil", cmd)
	}
	if !m.searchMode || !m.input.Focused() {
		t.Fatalf("slash did not enter focused search mode")
	}

	for _, r := range "git" {
		updated, _ = m.Update(keyRune(r))
		m = updated.(model)
	}

	if m.query != "git" || m.input.Value() != "git" {
		t.Fatalf("query/input = %q/%q, want git/git", m.query, m.input.Value())
	}
	if len(m.entries) != 1 || m.entries[0].ID != "gh1" {
		t.Fatalf("entries = %#v, want only gh1", m.entries)
	}
	if m.selected != 0 {
		t.Fatalf("selected = %d, want 0", m.selected)
	}
}

func TestSearchModeCtrlCQuits(t *testing.T) {
	m := NewModel(testVault())
	updated, _ := m.Update(keyRune('/'))
	m = updated.(model)

	updated, cmd := m.Update(key(tea.KeyCtrlC))
	m = updated.(model)

	if cmd == nil {
		t.Fatalf("ctrl+c cmd = nil, want quit command")
	}
	if m.query != "" || m.input.Value() != "" {
		t.Fatalf("ctrl+c changed query/input = %q/%q, want empty", m.query, m.input.Value())
	}
}

func TestSearchModeAcceptsNavigationLettersAsQuery(t *testing.T) {
	m := NewModel(testVault())
	updated, _ := m.Update(keyRune('/'))
	m = updated.(model)

	for _, r := range "qjk" {
		updated, _ := m.Update(keyRune(r))
		m = updated.(model)
	}

	if m.query != "qjk" || m.input.Value() != "qjk" {
		t.Fatalf("query/input = %q/%q, want qjk/qjk", m.query, m.input.Value())
	}
}

func TestSearchModeEmptyQueryRestoresFullList(t *testing.T) {
	m := NewModel(testVault())
	updated, _ := m.Update(keyRune('/'))
	m = updated.(model)

	for _, r := range "git" {
		updated, _ = m.Update(keyRune(r))
		m = updated.(model)
	}
	if len(m.entries) != 1 {
		t.Fatalf("filtered entries len = %d, want 1", len(m.entries))
	}

	for range "git" {
		updated, _ = m.Update(key(tea.KeyBackspace))
		m = updated.(model)
	}

	if m.query != "" || m.input.Value() != "" {
		t.Fatalf("query/input = %q/%q, want empty", m.query, m.input.Value())
	}
	if len(m.entries) != 2 {
		t.Fatalf("entries len = %d, want full list len 2", len(m.entries))
	}
	if m.entries[0].ID != "gh1" || m.entries[1].ID != "ssh" {
		t.Fatalf("entries = %#v, want full sorted list gh1, ssh", m.entries)
	}
}

func TestEscLeavesSearchModeAndKeepsQueryAndFilteredResults(t *testing.T) {
	m := NewModel(testVault())
	updated, _ := m.Update(keyRune('/'))
	m = updated.(model)
	for _, r := range "git" {
		updated, _ = m.Update(keyRune(r))
		m = updated.(model)
	}

	updated, cmd := m.Update(key(tea.KeyEsc))
	m = updated.(model)

	if cmd != nil {
		t.Fatalf("esc cmd = %v, want nil", cmd)
	}
	if m.searchMode || m.input.Focused() {
		t.Fatalf("esc did not leave focused search mode")
	}
	if m.query != "git" || m.input.Value() != "git" {
		t.Fatalf("query/input = %q/%q, want git/git", m.query, m.input.Value())
	}
	if len(m.entries) != 1 || m.entries[0].ID != "gh1" {
		t.Fatalf("entries = %#v, want filtered gh1 result", m.entries)
	}
}

func TestSearchModeCtrlUClearSearchRestoresFullList(t *testing.T) {
	m := NewModel(testVault())
	updated, _ := m.Update(keyRune('/'))
	m = updated.(model)
	for _, r := range "git" {
		updated, _ = m.Update(keyRune(r))
		m = updated.(model)
	}
	if len(m.entries) != 1 {
		t.Fatalf("filtered entries len = %d, want 1", len(m.entries))
	}

	updated, cmd := m.Update(key(tea.KeyCtrlU))
	m = updated.(model)

	if cmd != nil {
		t.Fatalf("ctrl+u cmd = %v, want nil", cmd)
	}
	if !m.searchMode || !m.input.Focused() {
		t.Fatalf("ctrl+u left focused search mode")
	}
	if m.query != "" || m.input.Value() != "" {
		t.Fatalf("query/input = %q/%q, want empty", m.query, m.input.Value())
	}
	if len(m.entries) != 2 {
		t.Fatalf("entries len = %d, want full list len 2", len(m.entries))
	}
	if m.entries[0].ID != "gh1" || m.entries[1].ID != "ssh" {
		t.Fatalf("entries = %#v, want full sorted list gh1, ssh", m.entries)
	}
}

func TestActionDoneReappliesInactiveSearchQuery(t *testing.T) {
	m := NewModel(testVault())
	updated, _ := m.Update(keyRune('/'))
	m = updated.(model)
	for _, r := range "git" {
		updated, _ = m.Update(keyRune(r))
		m = updated.(model)
	}
	updated, _ = m.Update(key(tea.KeyEsc))
	m = updated.(model)

	m.vault = app.NewVaultForItems(map[string]*storage.Item{
		"gh2": {Title: "GitHub backup token", Type: storage.TypeText, Modified: time.Date(2024, 1, 3, 0, 0, 0, 0, time.UTC)},
		"ssh": {Title: "SSH config", Type: storage.TypeText, Modified: time.Date(2024, 1, 2, 0, 0, 0, 0, time.UTC)},
	})
	updated, cmd := m.Update(actionDoneMsg{message: "Item added"})
	m = updated.(model)

	if cmd != nil {
		t.Fatalf("actionDone cmd = %v, want nil", cmd)
	}
	if m.searchMode {
		t.Fatalf("actionDone changed searchMode to true")
	}
	if m.query != "git" || m.input.Value() != "git" {
		t.Fatalf("query/input = %q/%q, want git/git", m.query, m.input.Value())
	}
	if len(m.entries) != 1 || m.entries[0].ID != "gh2" {
		t.Fatalf("entries = %#v, want refreshed filtered gh2 result", m.entries)
	}
	if m.status != "Item added" {
		t.Fatalf("status = %q, want Item added", m.status)
	}
}

func TestDeleteConfirmationState(t *testing.T) {
	m := NewModel(testVault())

	updated, cmd := m.Update(key(tea.KeyCtrlD))
	m = updated.(model)
	if cmd != nil {
		t.Fatalf("ctrl+d cmd = %v, want nil", cmd)
	}
	if !m.confirmDelete {
		t.Fatalf("ctrl+d did not enter delete confirmation")
	}

	updated, cmd = m.Update(key(tea.KeyEsc))
	m = updated.(model)
	if cmd != nil {
		t.Fatalf("esc cmd = %v, want nil", cmd)
	}
	if m.confirmDelete {
		t.Fatalf("esc did not cancel delete confirmation")
	}

	updated, _ = m.Update(key(tea.KeyCtrlD))
	m = updated.(model)
	updated, cmd = m.Update(keyRune('y'))
	m = updated.(model)
	if cmd == nil {
		t.Fatalf("confirm delete cmd = nil, want delete command")
	}
	if m.confirmDelete {
		t.Fatalf("y did not leave delete confirmation")
	}
}

func TestEmptyModelDoesNotPanicOnMovement(t *testing.T) {
	m := NewModel(app.NewVaultForItems(nil))

	keys := []tea.KeyMsg{
		key(tea.KeyUp),
		key(tea.KeyDown),
		keyRune('k'),
		keyRune('j'),
	}
	for _, msg := range keys {
		updated, cmd := m.Update(msg)
		m = updated.(model)
		if cmd != nil {
			t.Fatalf("movement cmd = %v, want nil", cmd)
		}
	}

	if m.selected != 0 || len(m.entries) != 0 {
		t.Fatalf("empty model selected/entries = %d/%d, want 0/0", m.selected, len(m.entries))
	}
}

func TestViewShowsEmptyVaultAndAddHint(t *testing.T) {
	m := NewModel(app.NewVaultForItems(nil))
	m.width = 80
	m.height = 24

	view := m.View()

	assertViewContains(t, view, "dredge")
	assertViewContains(t, view, "Your vault is empty")
	assertViewContains(t, view, "ctrl+a")
}

func TestViewShowsDeleteConfirmation(t *testing.T) {
	m := NewModel(testVault())
	updated, _ := m.Update(key(tea.KeyCtrlD))
	m = updated.(model)

	view := m.View()

	assertViewContains(t, view, "Delete gh1?")
	assertViewContains(t, view, "y")
	assertViewContains(t, view, "esc")
}

func TestViewShowsSearchNoResultsWithoutClearingQuery(t *testing.T) {
	m := NewModel(testVault())
	updated, _ := m.Update(keyRune('/'))
	m = updated.(model)
	for _, r := range "missing" {
		updated, _ = m.Update(keyRune(r))
		m = updated.(model)
	}

	view := m.View()

	assertViewContains(t, view, "missing")
	assertViewContains(t, view, "No results")
	if m.query != "missing" {
		t.Fatalf("query = %q, want missing", m.query)
	}
}

func TestViewShowsClearSearchHelp(t *testing.T) {
	m := NewModel(testVault())
	m.width = 80
	m.height = 24

	view := m.View()

	assertViewContains(t, view, "^U")
	assertViewContains(t, view, "clear")
}

func TestViewShowsBinaryMetadataOnly(t *testing.T) {
	size := int64(12)
	mode := uint32(0o600)
	m := NewModel(app.NewVaultForItems(map[string]*storage.Item{
		"bin": {
			Title:    "Key file",
			Tags:     []string{"keys"},
			Type:     storage.TypeBinary,
			Filename: "key.bin",
			Size:     &size,
			Mode:     &mode,
			Content:  storage.ItemContent{Text: "do not render"},
		},
	}))

	view := m.View()

	assertViewContains(t, view, "binary")
	assertViewContains(t, view, "key.bin")
	assertViewContains(t, view, "12 bytes")
	if strings.Contains(view, "do not render") {
		t.Fatalf("View() rendered binary content: %q", view)
	}
}

func TestTruncatePreservesValidUTF8(t *testing.T) {
	got := truncate("日本語abc", 5)

	if !utf8.ValidString(got) {
		t.Fatalf("truncate() produced invalid UTF-8: %q", got)
	}
	if lipgloss.Width(got) > 5 {
		t.Fatalf("truncate() width = %d, want <= 5 for %q", lipgloss.Width(got), got)
	}
	if got == "日本語abc" {
		t.Fatalf("truncate() = %q, want truncated output", got)
	}
}

func TestViewUsesHeightToLimitLargeVault(t *testing.T) {
	items := make(map[string]*storage.Item)
	for i := range 20 {
		id := fmt.Sprintf("id%02d", i)
		items[id] = &storage.Item{
			Title:    fmt.Sprintf("Item %02d", i),
			Type:     storage.TypeText,
			Modified: time.Date(2024, 1, 1, 0, i, 0, 0, time.UTC),
			Content:  storage.ItemContent{Text: "content"},
		}
	}
	m := NewModel(app.NewVaultForItems(items))
	m.width = 50
	m.height = 8

	view := m.View()
	lines := strings.Split(view, "\n")

	if len(lines) > m.height {
		t.Fatalf("View() rendered %d lines, want <= %d:\n%s", len(lines), m.height, view)
	}
}

func TestViewKeepsSelectedItemVisible(t *testing.T) {
	items := make(map[string]*storage.Item)
	for i := range 20 {
		id := fmt.Sprintf("id%02d", i)
		items[id] = &storage.Item{
			Title:    fmt.Sprintf("Item %02d", i),
			Type:     storage.TypeText,
			Modified: time.Date(2024, 1, 1, 0, i, 0, 0, time.UTC),
		}
	}
	m := NewModel(app.NewVaultForItems(items))
	m.width = 50
	m.height = 12
	m.selected = len(m.entries) - 1

	view := m.View()

	assertViewContains(t, view, "id00")
}

func TestViewRespectsTinyTerminalHeights(t *testing.T) {
	for _, height := range []int{1, 2, 3, 4} {
		t.Run(fmt.Sprintf("height_%d", height), func(t *testing.T) {
			m := NewModel(testVault())
			m.width = 50
			m.height = height

			view := m.View()
			lines := renderedLineCount(view)

			if lines > height {
				t.Fatalf("View() rendered %d lines, want <= %d:\n%s", lines, height, view)
			}
			if height >= 1 && !strings.Contains(view, "dredge") {
				t.Fatalf("View() = %q, want title retained for tiny height", view)
			}
		})
	}
}

func TestViewBoundsLongStatusAndBinaryFilename(t *testing.T) {
	longFilename := "this-is-a-very-long-binary-filename-that-should-not-overflow-the-pane.bin"
	m := NewModel(app.NewVaultForItems(map[string]*storage.Item{
		"bin": {
			Title:    "Binary",
			Type:     storage.TypeBinary,
			Filename: longFilename,
		},
	}))
	m.width = 30
	m.height = 24
	m.status = "this status message is intentionally far too long for a narrow terminal"

	view := m.View()

	assertLinesWithinWidth(t, view, m.width)
	if strings.Contains(view, longFilename) {
		t.Fatalf("View() included unbounded filename %q in:\n%s", longFilename, view)
	}
}

func testVault() *app.Vault {
	oldTime := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	newTime := time.Date(2024, 1, 2, 0, 0, 0, 0, time.UTC)
	return app.NewVaultForItems(map[string]*storage.Item{
		"ssh": {Title: "SSH config", Tags: []string{"dotfiles"}, Type: storage.TypeText, Modified: oldTime},
		"gh1": {Title: "GitHub token", Tags: []string{"keys", "api"}, Type: storage.TypeText, Modified: newTime},
	})
}

func key(keyType tea.KeyType) tea.KeyMsg {
	return tea.KeyMsg{Type: keyType}
}

func keyRune(r rune) tea.KeyMsg {
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}}
}

func assertViewContains(t *testing.T, view, want string) {
	t.Helper()
	if !strings.Contains(view, want) {
		t.Fatalf("View() missing %q in:\n%s", want, view)
	}
}

func assertLinesWithinWidth(t *testing.T, view string, width int) {
	t.Helper()
	for _, line := range strings.Split(view, "\n") {
		if got := lipgloss.Width(line); got > width {
			t.Fatalf("line width = %d, want <= %d for %q in:\n%s", got, width, line, view)
		}
	}
}

func renderedLineCount(view string) int {
	if view == "" {
		return 0
	}
	return len(strings.Split(view, "\n"))
}
