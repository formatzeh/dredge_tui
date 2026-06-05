# dredge TUI Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build a Bubble Tea TUI for dredge with live fuzzy search, responsive layout, editor-backed add/edit, and confirmed delete.

**Architecture:** Add a minimal `internal/app` service layer around vault operations needed by the TUI. Add `internal/tui` for Bubble Tea state, rendering, and key handling. Wire a new `dredge tui` command through the existing CLI setup so global `--password`, `DREDGE_PASSWORD`, vault override, self-healing, and initialization behavior stay unchanged.

**Tech Stack:** Go 1.25.5, Charm Bubble Tea, Charm Bubbles textinput, Charm Lip Gloss, existing `internal/crypto`, `internal/storage`, `internal/search`, `internal/session`, `internal/editor`, `internal/commands`.

---

## File Structure

- Create `internal/app/vault.go`: service layer for loading decrypted items, sorting, searching, editor-backed add/edit, and trash-backed delete.
- Create `internal/app/vault_test.go`: tests for in-memory list/search behavior and delete helpers where practical.
- Create `internal/tui/model.go`: Bubble Tea model state, constructor, update logic, live search, resize handling, action command message types.
- Create `internal/tui/view.go`: rendering functions for responsive list/preview/status/help layout.
- Create `internal/tui/model_test.go`: model-level tests for key handling, live search, delete confirmation, resize state, and empty list behavior.
- Create `internal/tui/run.go`: public `Run()` entrypoint that loads the app vault and starts Bubble Tea.
- Modify `cmd/dredge/main.go`: add `tui` command with `ui` alias and mark it non-passive so existing auth/init setup runs.
- Modify `go.mod` and `go.sum`: add Bubble Tea, Bubbles, and Lip Gloss dependencies.

## Task 1: Add TUI Dependencies

**Files:**
- Modify: `go.mod`
- Modify: `go.sum`

- [ ] **Step 1: Add Charm dependencies**

Run:

```bash
go get github.com/charmbracelet/bubbletea@latest github.com/charmbracelet/bubbles@latest github.com/charmbracelet/lipgloss@latest
```

Expected: `go.mod` gains direct or indirect Charm dependencies, and `go.sum` updates.

- [ ] **Step 2: Verify module graph still resolves**

Run:

```bash
go test ./...
```

Expected: all existing tests pass.

- [ ] **Step 3: Commit dependency update**

Run:

```bash
git add go.mod go.sum
git commit -m "build: add tui dependencies"
```

Expected: commit succeeds with only `go.mod` and `go.sum` staged.

## Task 2: Add Minimal App Vault Service

**Files:**
- Create: `internal/app/vault.go`
- Create: `internal/app/vault_test.go`

- [ ] **Step 1: Write failing app tests**

Create `internal/app/vault_test.go`:

```go
package app

import (
	"reflect"
	"testing"
	"time"

	"github.com/DeprecatedLuar/dredge-cargo/internal/storage"
)

func TestVaultListSortsByModifiedDescending(t *testing.T) {
	oldTime := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	newTime := time.Date(2024, 1, 2, 0, 0, 0, 0, time.UTC)
	v := NewVaultForItems(map[string]*storage.Item{
		"old": {Title: "Old", Type: storage.TypeText, Modified: oldTime},
		"new": {Title: "New", Type: storage.TypeText, Modified: newTime},
	})

	entries := v.List()
	got := []string{entries[0].ID, entries[1].ID}
	want := []string{"new", "old"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("List() IDs = %v, want %v", got, want)
	}
}

func TestVaultSearchUsesLoadedItems(t *testing.T) {
	v := NewVaultForItems(map[string]*storage.Item{
		"gh1": {Title: "GitHub token", Tags: []string{"keys", "api"}, Type: storage.TypeText, Content: storage.ItemContent{Text: "secret"}},
		"ssh": {Title: "SSH config", Tags: []string{"dotfiles"}, Type: storage.TypeText, Content: storage.ItemContent{Text: "host"}},
	})

	results := v.Search("github")
	if len(results) != 1 || results[0].ID != "gh1" {
		t.Fatalf("Search() = %#v, want only gh1", results)
	}
}

func TestVaultSelectedEntryByID(t *testing.T) {
	v := NewVaultForItems(map[string]*storage.Item{
		"abc": {Title: "Alpha", Type: storage.TypeText},
	})

	entry, ok := v.Entry("abc")
	if !ok {
		t.Fatalf("Entry() ok = false, want true")
	}
	if entry.ID != "abc" || entry.Item.Title != "Alpha" {
		t.Fatalf("Entry() = %#v, want abc Alpha", entry)
	}
}
```

- [ ] **Step 2: Run tests to verify failure**

Run:

```bash
go test ./internal/app
```

Expected: fail because `NewVaultForItems`, `Vault.List`, `Vault.Search`, and `Vault.Entry` do not exist.

- [ ] **Step 3: Implement app vault service**

Create `internal/app/vault.go`:

```go
package app

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"os"
	"sort"

	"github.com/DeprecatedLuar/dredge-cargo/internal/crypto"
	"github.com/DeprecatedLuar/dredge-cargo/internal/editor"
	"github.com/DeprecatedLuar/dredge-cargo/internal/search"
	"github.com/DeprecatedLuar/dredge-cargo/internal/session"
	"github.com/DeprecatedLuar/dredge-cargo/internal/storage"
)

const maxIDRetries = 10

const idLength = 3

type Vault struct {
	key   []byte
	items map[string]*storage.Item
}

type ItemEntry struct {
	ID   string
	Item *storage.Item
}

func LoadVault() (*Vault, error) {
	key, err := crypto.GetKeyWithVerification()
	if err != nil {
		return nil, fmt.Errorf("key error: %w", err)
	}

	v := &Vault{key: key, items: map[string]*storage.Item{}}
	if err := v.Reload(); err != nil {
		return nil, err
	}
	return v, nil
}

func NewVaultForItems(items map[string]*storage.Item) *Vault {
	copyItems := make(map[string]*storage.Item, len(items))
	for id, item := range items {
		copyItems[id] = item
	}
	return &Vault{items: copyItems}
}

func (v *Vault) Reload() error {
	ids, err := storage.ListItemIDs()
	if err != nil {
		return fmt.Errorf("failed to list items: %w", err)
	}

	items := make(map[string]*storage.Item, len(ids))
	for _, id := range ids {
		item, err := storage.ReadItem(id, v.key)
		if err != nil {
			continue
		}
		items[id] = item
	}
	v.items = items
	return nil
}

func (v *Vault) List() []ItemEntry {
	entries := make([]ItemEntry, 0, len(v.items))
	for id, item := range v.items {
		entries = append(entries, ItemEntry{ID: id, Item: item})
	}
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].Item.Modified.After(entries[j].Item.Modified)
	})
	return entries
}

func (v *Vault) Search(query string) []search.Result {
	return search.Search(v.items, query)
}

func (v *Vault) Entry(id string) (ItemEntry, bool) {
	item, ok := v.items[id]
	if !ok {
		return ItemEntry{}, false
	}
	return ItemEntry{ID: id, Item: item}, true
}

func (v *Vault) AddViaEditor() error {
	item, err := editor.OpenForNewItem("", nil)
	if err != nil {
		return fmt.Errorf("failed to create item via editor: %w", err)
	}

	id, err := generateUniqueID()
	if err != nil {
		return err
	}
	if err := storage.CreateItem(id, item, v.key); err != nil {
		return fmt.Errorf("failed to create item: %w", err)
	}
	return v.Reload()
}

func (v *Vault) EditViaEditor(id string) error {
	item, err := storage.ReadItem(id, v.key)
	if err != nil {
		return fmt.Errorf("failed to read item [%s]: %w", id, err)
	}
	updated, err := editor.OpenForExisting(item)
	if err != nil {
		return fmt.Errorf("failed to edit item: %w", err)
	}
	if err := storage.UpdateItem(id, updated, v.key); err != nil {
		return fmt.Errorf("failed to update item: %w", err)
	}
	return v.Reload()
}

func (v *Vault) Delete(id string) error {
	if _, ok := v.Entry(id); !ok {
		return fmt.Errorf("item [%s] not found", id)
	}
	if storage.IsLinked(id) {
		if err := storage.Unlink(id); err != nil {
			fmt.Fprintf(os.Stderr, "Warning: failed to unlink item [%s]: %v\n", id, err)
		}
	}
	if err := storage.MoveToTrash(id); err != nil {
		return fmt.Errorf("failed to move item [%s] to trash: %w", id, err)
	}
	if err := session.CacheDeleted([]string{id}); err != nil {
		fmt.Fprintf(os.Stderr, "Warning: failed to cache deleted ID: %v\n", err)
	}
	return v.Reload()
}

func generateUniqueID() (string, error) {
	for i := 0; i < maxIDRetries; i++ {
		id, err := generateID()
		if err != nil {
			return "", fmt.Errorf("failed to generate ID: %w", err)
		}
		exists, err := storage.ItemExists(id)
		if err != nil {
			return "", fmt.Errorf("failed to check item existence: %w", err)
		}
		if !exists {
			return id, nil
		}
	}
	return "", fmt.Errorf("failed to generate unique ID after %d attempts", maxIDRetries)
}

func generateID() (string, error) {
	bytes := make([]byte, idLength)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	id := base64.RawURLEncoding.EncodeToString(bytes)
	return id[:idLength], nil
}
```

- [ ] **Step 4: Run app tests**

Run:

```bash
go test ./internal/app
```

Expected: pass.

- [ ] **Step 5: Run full tests**

Run:

```bash
go test ./...
```

Expected: pass.

- [ ] **Step 6: Commit app layer**

Run:

```bash
git add internal/app/vault.go internal/app/vault_test.go
git commit -m "feat: add vault app service"
```

Expected: commit succeeds.

## Task 3: Add Testable TUI Model State

**Files:**
- Create: `internal/tui/model.go`
- Create: `internal/tui/model_test.go`

- [ ] **Step 1: Write failing model tests**

Create `internal/tui/model_test.go`:

```go
package tui

import (
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/DeprecatedLuar/dredge-cargo/internal/app"
	"github.com/DeprecatedLuar/dredge-cargo/internal/storage"
)

func testModel() model {
	v := app.NewVaultForItems(map[string]*storage.Item{
		"gh1": {Title: "GitHub token", Tags: []string{"keys"}, Type: storage.TypeText, Modified: time.Date(2024, 1, 3, 0, 0, 0, 0, time.UTC), Content: storage.ItemContent{Text: "secret"}},
		"ssh": {Title: "SSH config", Tags: []string{"dotfiles"}, Type: storage.TypeText, Modified: time.Date(2024, 1, 2, 0, 0, 0, 0, time.UTC), Content: storage.ItemContent{Text: "host"}},
	})
	return NewModel(v)
}

func TestWindowSizeUpdatesDimensions(t *testing.T) {
	m := testModel()
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 40})
	m = updated.(model)
	if m.width != 100 || m.height != 40 {
		t.Fatalf("dimensions = %dx%d, want 100x40", m.width, m.height)
	}
}

func TestSlashEntersSearchModeAndLiveSearchFilters(t *testing.T) {
	m := testModel()
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	m = updated.(model)
	if !m.searchMode {
		t.Fatalf("searchMode = false, want true")
	}

	for _, r := range []rune("github") {
		updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		m = updated.(model)
	}
	if m.query != "github" {
		t.Fatalf("query = %q, want github", m.query)
	}
	if len(m.entries) != 1 || m.entries[0].ID != "gh1" {
		t.Fatalf("entries = %#v, want only gh1", m.entries)
	}
}

func TestDeleteConfirmationState(t *testing.T) {
	m := testModel()
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyCtrlD})
	m = updated.(model)
	if !m.confirmDelete {
		t.Fatalf("confirmDelete = false, want true")
	}

	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = updated.(model)
	if m.confirmDelete {
		t.Fatalf("confirmDelete = true after esc, want false")
	}
}

func TestEmptyModelDoesNotPanicOnMovement(t *testing.T) {
	m := NewModel(app.NewVaultForItems(nil))
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m = updated.(model)
	if m.selected != 0 {
		t.Fatalf("selected = %d, want 0", m.selected)
	}
}
```

- [ ] **Step 2: Run tests to verify failure**

Run:

```bash
go test ./internal/tui
```

Expected: fail because `model` and `NewModel` do not exist.

- [ ] **Step 3: Implement model state and live search**

Create `internal/tui/model.go`:

```go
package tui

import (
	"fmt"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/bubbles/textinput"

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

type reloadMsg struct{ err error }
type actionMsg struct {
	message string
	err     error
}

func NewModel(vault *app.Vault) model {
	input := textinput.New()
	input.Prompt = "/ "
	input.CharLimit = 256
	input.Width = 40

	m := model{vault: vault, input: input}
	m.resetEntries()
	return m
}

func (m model) Init() tea.Cmd { return nil }

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.input.Width = max(10, msg.Width/2)
		return m, nil
	case reloadMsg:
		if msg.err != nil {
			m.err = msg.err
			return m, nil
		}
		m.err = nil
		m.status = "vault reloaded"
		m.applyFilter()
		return m, nil
	case actionMsg:
		if msg.err != nil {
			m.err = msg.err
			return m, nil
		}
		m.err = nil
		m.status = msg.message
		m.applyFilter()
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
			m.status = "delete cancelled"
			return m, nil
		case "y", "Y":
			id, ok := m.selectedID()
			m.confirmDelete = false
			if !ok {
				m.status = "no item selected"
				return m, nil
			}
			return m, m.deleteCmd(id)
		}
	}

	if m.searchMode {
		switch msg.String() {
		case "esc":
			m.searchMode = false
			m.input.Blur()
			return m, nil
		case "up", "ctrl+p":
			m.move(-1)
			return m, nil
		case "down", "ctrl+n":
			m.move(1)
			return m, nil
		case "enter":
			return m.editSelected()
		}
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		m.query = m.input.Value()
		m.applyFilter()
		return m, cmd
	}

	switch msg.String() {
	case "q", "ctrl+c":
		return m, tea.Quit
	case "/":
		m.searchMode = true
		m.input.Focus()
		return m, nil
	case "up", "k":
		m.move(-1)
		return m, nil
	case "down", "j":
		m.move(1)
		return m, nil
	case "enter", "ctrl+e":
		return m.editSelected()
	case "ctrl+a":
		return m, m.addCmd()
	case "ctrl+d":
		if _, ok := m.selectedID(); ok {
			m.confirmDelete = true
		} else {
			m.status = "no item selected"
		}
		return m, nil
	}
	return m, nil
}

func (m *model) resetEntries() {
	m.entries = m.vault.List()
	m.clampSelected()
}

func (m *model) applyFilter() {
	if m.query == "" {
		m.entries = m.vault.List()
	} else {
		results := m.vault.Search(m.query)
		m.entries = make([]app.ItemEntry, 0, len(results))
		for _, result := range results {
			m.entries = append(m.entries, app.ItemEntry{ID: result.ID, Item: result.Item})
		}
	}
	m.clampSelected()
}

func (m *model) move(delta int) {
	if len(m.entries) == 0 {
		m.selected = 0
		return
	}
	m.selected += delta
	m.clampSelected()
}

func (m *model) clampSelected() {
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

func (m model) selectedID() (string, bool) {
	if len(m.entries) == 0 || m.selected < 0 || m.selected >= len(m.entries) {
		return "", false
	}
	return m.entries[m.selected].ID, true
}

func (m model) editSelected() (tea.Model, tea.Cmd) {
	id, ok := m.selectedID()
	if !ok {
		m.status = "no item selected"
		return m, nil
	}
	return m, m.editCmd(id)
}

func (m model) addCmd() tea.Cmd {
	return tea.Sequence(
		tea.ExitAltScreen,
		func() tea.Msg {
			return actionMsg{message: "item added", err: m.vault.AddViaEditor()}
		},
		tea.EnterAltScreen,
	)
}

func (m model) editCmd(id string) tea.Cmd {
	return tea.Sequence(
		tea.ExitAltScreen,
		func() tea.Msg {
			return actionMsg{message: fmt.Sprintf("edited [%s]", id), err: m.vault.EditViaEditor(id)}
		},
		tea.EnterAltScreen,
	)
}

func (m model) deleteCmd(id string) tea.Cmd {
	return func() tea.Msg {
		return actionMsg{message: fmt.Sprintf("deleted [%s]", id), err: m.vault.Delete(id)}
	}
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
```

The tests do not execute `addCmd` or `editCmd`. Manual smoke testing verifies that leaving and re-entering the alternate screen gives the editor access to the terminal.

- [ ] **Step 4: Run model tests**

Run:

```bash
go test ./internal/tui
```

Expected: pass after resolving any Bubble Tea API mismatch.

- [ ] **Step 5: Run full tests**

Run:

```bash
go test ./...
```

Expected: pass.

- [ ] **Step 6: Commit model**

Run:

```bash
git add internal/tui/model.go internal/tui/model_test.go
git commit -m "feat: add tui model state"
```

Expected: commit succeeds.

## Task 4: Add Responsive TUI Rendering

**Files:**
- Create: `internal/tui/view.go`
- Modify: `internal/tui/model_test.go`

- [ ] **Step 1: Add failing view tests**

Append to `internal/tui/model_test.go`:

```go
func TestViewShowsEmptyVaultAndAddHint(t *testing.T) {
	m := NewModel(app.NewVaultForItems(nil))
	m.width = 80
	m.height = 24
	view := m.View()
	if !strings.Contains(view, "No items") {
		t.Fatalf("View() = %q, want empty vault message", view)
	}
	if !strings.Contains(view, "ctrl+a") {
		t.Fatalf("View() = %q, want ctrl+a hint", view)
	}
}

func TestViewShowsDeleteConfirmation(t *testing.T) {
	m := testModel()
	m.confirmDelete = true
	view := m.View()
	if !strings.Contains(view, "Delete") || !strings.Contains(view, "y") || !strings.Contains(view, "esc") {
		t.Fatalf("View() = %q, want delete confirmation", view)
	}
}
```

Add `strings` to the import list in `internal/tui/model_test.go`:

```go
import (
	"strings"
	"testing"
	"time"
)
```

- [ ] **Step 2: Run tests to verify failure**

Run:

```bash
go test ./internal/tui
```

Expected: fail because `View` does not exist.

- [ ] **Step 3: Implement responsive view**

Create `internal/tui/view.go`:

```go
package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/DeprecatedLuar/dredge-cargo/internal/app"
	"github.com/DeprecatedLuar/dredge-cargo/internal/storage"
	"github.com/DeprecatedLuar/dredge-cargo/internal/ui"
)

var (
	titleStyle    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("75"))
	selectedStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("229")).Background(lipgloss.Color("57"))
	dimStyle      = lipgloss.NewStyle().Foreground(lipgloss.Color("241"))
	errorStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("203"))
)

func (m model) View() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render("dredge"))
	b.WriteString("\n")
	b.WriteString(m.searchLine())
	b.WriteString("\n\n")

	if m.width > 100 {
		b.WriteString(m.wideBody())
	} else {
		b.WriteString(m.narrowBody())
	}

	b.WriteString("\n")
	b.WriteString(m.statusLine())
	b.WriteString("\n")
	b.WriteString(dimStyle.Render("↑/↓ move  / search  enter edit  ctrl+a add  ctrl+e edit  ctrl+d delete  q quit"))
	return b.String()
}

func (m model) searchLine() string {
	if m.searchMode {
		return m.input.View()
	}
	if m.query != "" {
		return dimStyle.Render("/ " + m.query)
	}
	return dimStyle.Render("/ search")
}

func (m model) wideBody() string {
	listWidth := m.width / 2
	previewWidth := m.width - listWidth - 4
	list := lipgloss.NewStyle().Width(listWidth).Render(m.listView(listWidth))
	preview := lipgloss.NewStyle().Width(previewWidth).Render(m.previewView(previewWidth))
	return lipgloss.JoinHorizontal(lipgloss.Top, list, "  ", preview)
}

func (m model) narrowBody() string {
	width := m.width
	if width <= 0 {
		width = 80
	}
	return m.listView(width) + "\n\n" + m.previewView(width)
}

func (m model) listView(width int) string {
	if len(m.entries) == 0 {
		if m.query != "" {
			return dimStyle.Render("No results")
		}
		return dimStyle.Render("No items. Press ctrl+a to add one.")
	}

	limit := m.height - 8
	if limit < 5 {
		limit = 5
	}
	if limit > len(m.entries) {
		limit = len(m.entries)
	}

	var b strings.Builder
	for i := 0; i < limit; i++ {
		entry := m.entries[i]
		line := ui.FormatItem(entry.ID, entry.Item.Title, entry.Item.Tags, "it#")
		if entry.Item.Type == storage.TypeBinary {
			line = strings.Replace(line, "["+entry.ID+"]", "<"+entry.ID+">", 1)
		}
		line = truncate(line, width-2)
		if i == m.selected {
			line = selectedStyle.Render("> " + line)
		} else {
			line = "  " + line
		}
		b.WriteString(line)
		if i < limit-1 {
			b.WriteString("\n")
		}
	}
	return b.String()
}

func (m model) previewView(width int) string {
	if len(m.entries) == 0 {
		return dimStyle.Render("Nothing selected")
	}
	entry := m.entries[m.selected]
	var b strings.Builder
	b.WriteString(titleStyle.Render(entry.Item.Title))
	b.WriteString("\n")
	b.WriteString(dimStyle.Render(fmt.Sprintf("[%s] %s", entry.ID, entry.Item.Type)))
	b.WriteString("\n\n")
	if entry.Item.Type == storage.TypeBinary {
		b.WriteString(binaryPreview(entry))
	} else {
		b.WriteString(truncateMultiline(entry.Item.Content.Text, width, max(3, m.height-12)))
	}
	return b.String()
}

func binaryPreview(entry app.ItemEntry) string {
	parts := []string{"binary item"}
	if entry.Item.Filename != "" {
		parts = append(parts, "file: "+entry.Item.Filename)
	}
	if entry.Item.Size != nil {
		parts = append(parts, fmt.Sprintf("size: %d bytes", *entry.Item.Size))
	}
	return strings.Join(parts, "\n")
}

func (m model) statusLine() string {
	if m.confirmDelete {
		if id, ok := m.selectedID(); ok {
			return errorStyle.Render(fmt.Sprintf("Delete [%s]? y confirm, esc cancel", id))
		}
	}
	if m.err != nil {
		return errorStyle.Render(m.err.Error())
	}
	if m.status != "" {
		return dimStyle.Render(m.status)
	}
	return dimStyle.Render(fmt.Sprintf("%d items", len(m.entries)))
}

func truncate(s string, maxLen int) string {
	if maxLen <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= maxLen {
		return s
	}
	if maxLen == 1 {
		return "…"
	}
	return string(runes[:maxLen-1]) + "…"
}

func truncateMultiline(s string, width, lines int) string {
	parts := strings.Split(s, "\n")
	if lines > len(parts) {
		lines = len(parts)
	}
	if lines < 0 {
		lines = 0
	}
	out := make([]string, 0, lines)
	for i := 0; i < lines; i++ {
		out = append(out, truncate(parts[i], width))
	}
	return strings.Join(out, "\n")
}
```

- [ ] **Step 4: Run TUI tests**

Run:

```bash
go test ./internal/tui
```

Expected: pass.

- [ ] **Step 5: Run full tests**

Run:

```bash
go test ./...
```

Expected: pass.

- [ ] **Step 6: Commit rendering**

Run:

```bash
git add internal/tui/view.go internal/tui/model_test.go
git commit -m "feat: render responsive tui"
```

Expected: commit succeeds.

## Task 5: Add TUI Entrypoint and CLI Command

**Files:**
- Create: `internal/tui/run.go`
- Modify: `cmd/dredge/main.go`

- [ ] **Step 1: Add TUI runner**

Create `internal/tui/run.go`:

```go
package tui

import (
	"github.com/DeprecatedLuar/dredge-cargo/internal/app"
	tea "github.com/charmbracelet/bubbletea"
)

func Run() error {
	vault, err := app.LoadVault()
	if err != nil {
		return err
	}
	p := tea.NewProgram(NewModel(vault), tea.WithAltScreen())
	_, err = p.Run()
	return err
}
```

- [ ] **Step 2: Wire CLI command**

Modify imports in `cmd/dredge/main.go` to add:

```go
"github.com/DeprecatedLuar/dredge-cargo/internal/tui"
```

Add this command to the `Commands` slice near `list` or after `search`:

```go
{
	Name:    "tui",
	Aliases: []string{"ui"},
	Usage:   "Open the interactive terminal UI",
	Action: func(c *cli.Context) error {
		return tui.Run()
	},
},
```

Do not add `tui` or `ui` to `passiveCommands`; the TUI must run the same initialization and auth setup as vault-accessing commands.

- [ ] **Step 3: Format changed Go files**

Run:

```bash
gofmt -w internal/tui/run.go cmd/dredge/main.go internal/tui/model.go internal/tui/view.go internal/app/vault.go internal/app/vault_test.go internal/tui/model_test.go
```

Expected: no output.

- [ ] **Step 4: Run full tests**

Run:

```bash
go test ./...
```

Expected: pass.

- [ ] **Step 5: Build binary**

Run:

```bash
go build -o /tmp/opencode/dredge-tui ./cmd/dredge
```

Expected: build succeeds and writes `/tmp/opencode/dredge-tui`.

- [ ] **Step 6: Commit CLI wiring**

Run:

```bash
git add internal/tui/run.go cmd/dredge/main.go
git commit -m "feat: add tui command"
```

Expected: commit succeeds.

## Task 6: Verify Editor Alternate-Screen Behavior

**Files:**
- Modify: `internal/tui/model.go` only if manual smoke testing shows the editor does not own the terminal cleanly

- [ ] **Step 1: Try compile after CLI wiring**

Run:

```bash
go test ./internal/tui
```

Expected: pass.

- [ ] **Step 2: Manually verify editor terminal handoff**

Run the TUI against a test vault and press `ctrl+a` and `ctrl+e`:

```bash
/tmp/opencode/dredge-tui tui
```

Expected: the alternate screen disappears while the editor is open, the editor receives keyboard input normally, and the TUI returns after editor exit.

- [ ] **Step 3: If handoff fails, use direct command fallback**

If the editor cannot own the terminal while `tea.Sequence(tea.ExitAltScreen, ..., tea.EnterAltScreen)` is used, replace `addCmd` and `editCmd` in `internal/tui/model.go` with direct commands and retest:

```go
func (m model) addCmd() tea.Cmd {
	return func() tea.Msg {
		return actionMsg{message: "item added", err: m.vault.AddViaEditor()}
	}
}

func (m model) editCmd(id string) tea.Cmd {
	return func() tea.Msg {
		return actionMsg{message: fmt.Sprintf("edited [%s]", id), err: m.vault.EditViaEditor(id)}
	}
}
```

- [ ] **Step 4: Run TUI tests**

Run:

```bash
go test ./internal/tui
```

Expected: pass.

- [ ] **Step 5: Run full tests and build**

Run:

```bash
go test ./... && go build -o /tmp/opencode/dredge-tui ./cmd/dredge
```

Expected: tests pass and build succeeds.

- [ ] **Step 6: Commit editor handoff fix only if changes were needed**

Run:

```bash
git add internal/tui/model.go internal/tui/model_test.go
git commit -m "fix: suspend tui for editor actions"
```

Expected: commit succeeds if files changed. Skip this commit if Task 6 made no changes.

## Task 7: Manual Smoke Test Checklist

**Files:**
- No required file changes

- [ ] **Step 1: Run automated verification**

Run:

```bash
go test ./...
```

Expected: pass.

- [ ] **Step 2: Build smoke binary**

Run:

```bash
go build -o /tmp/opencode/dredge-tui ./cmd/dredge
```

Expected: build succeeds.

- [ ] **Step 3: Manually verify launch and existing unlock path**

Run one of these against a test vault:

```bash
DREDGE_PASSWORD='test-password' /tmp/opencode/dredge-tui tui
```

or:

```bash
/tmp/opencode/dredge-tui --password 'test-password' tui
```

Expected: TUI launches without prompting when password is correct. It prompts or errors through existing behavior when no cached key or password is available.

- [ ] **Step 4: Manually verify live fuzzy search**

In the TUI:

```text
Press /
Type part of an item title, tag, or content
Do not press enter
```

Expected: the list filters on each typed character. Empty results show a no-results state without clearing the query.

- [ ] **Step 5: Manually verify resize behavior**

In the TUI:

```text
Resize the terminal wider than 100 columns
Resize it narrower than 100 columns
```

Expected: wide view uses side-by-side list and preview. narrow view stacks or reduces preview without crashing or reloading vault data.

- [ ] **Step 6: Manually verify editor-backed actions**

In the TUI:

```text
Press ctrl+a, create a test item, save and exit editor
Select the test item
Press ctrl+e, edit it, save and exit editor
Press ctrl+d, press esc
Press ctrl+d, press y
```

Expected: add and edit open the configured editor and return to the TUI with reloaded data. `esc` cancels delete. `y` moves the item to trash and removes it from the list.

- [ ] **Step 7: Commit any manual-smoke fixes**

If manual smoke testing required fixes, commit only those changed files:

```bash
git status --short
git add <changed-files>
git commit -m "fix: polish tui smoke test issues"
```

Expected: only intended TUI/app/CLI files are committed.
