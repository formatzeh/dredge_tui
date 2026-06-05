# TUI Visual Redesign — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Replace the plain-text TUI rendering with the "Clean Borders" visual style — rounded pane borders, a color palette (cyan/blue/purple/green), row highlight on selection, and a styled status/help bar.

**Architecture:** All changes are confined to `internal/tui/view.go`. The model, run, and app layers are untouched. Rendering helpers build manually-constructed bordered boxes so the title can be embedded in the top border edge without post-processing lipgloss output. Colors are applied via lipgloss style `.Render()` calls; layout math uses `lipgloss.Width()` for visual width.

**Tech Stack:** Go, `github.com/charmbracelet/lipgloss v1.1.0`, `github.com/charmbracelet/bubbletea v1.3.10`

---

## File map

| File | Change |
|---|---|
| `internal/tui/view.go` | Full restyle — all render functions, new helpers, new style vars |
| `internal/tui/model_test.go` | Update one assertion that checks for `">"` marker (now `"▶"`) |

---

## Task 1: Define styles and add rendering helpers

**Files:**
- Modify: `internal/tui/view.go`

- [ ] **Step 1: Replace the single style var with the full palette**

Delete the existing `var titleStyle = ...` line and replace it with the block below at the top of the file (after imports):

```go
var (
	// header
	headerTitleStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#79c0ff"))
	headerSubStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("#8b949e"))

	// search bar
	searchPromptStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#58a6ff"))

	// pane borders and titles
	borderSt     = lipgloss.NewStyle().Foreground(lipgloss.Color("#30363d"))
	paneTitleSt  = lipgloss.NewStyle().Foreground(lipgloss.Color("#f0f6fc"))

	// list rows
	arrowSt         = lipgloss.NewStyle().Foreground(lipgloss.Color("#58a6ff"))
	selIDSt         = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#f0f6fc"))
	selTitleSt      = lipgloss.NewStyle().Foreground(lipgloss.Color("#f0f6fc"))
	inactiveSt      = lipgloss.NewStyle().Foreground(lipgloss.Color("#8b949e"))
	typeBadgeTextSt = lipgloss.NewStyle().Foreground(lipgloss.Color("#e3b341"))
	typeBadgeBinSt  = lipgloss.NewStyle().Foreground(lipgloss.Color("#d29922"))
	tagSt           = lipgloss.NewStyle().Foreground(lipgloss.Color("#bc8cff"))
	selRowBgSt      = lipgloss.NewStyle().Background(lipgloss.Color("#1c2d42"))

	// preview
	previewIDSt    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#79c0ff"))
	previewLabelSt = lipgloss.NewStyle().Foreground(lipgloss.Color("#484f58"))
	contentKeySt   = lipgloss.NewStyle().Foreground(lipgloss.Color("#56d364"))

	// status
	dotReadySt   = lipgloss.NewStyle().Foreground(lipgloss.Color("#56d364"))
	dotErrorSt   = lipgloss.NewStyle().Foreground(lipgloss.Color("#f85149"))
	dotConfirmSt = lipgloss.NewStyle().Foreground(lipgloss.Color("#e3b341"))

	// help bar
	helpKeySt  = lipgloss.NewStyle().Foreground(lipgloss.Color("#484f58"))
	helpDescSt = lipgloss.NewStyle().Foreground(lipgloss.Color("#8b949e"))
	separatorSt = lipgloss.NewStyle().Foreground(lipgloss.Color("#30363d"))
)
```

- [ ] **Step 2: Add the `renderPane` helper after the style vars**

`renderPane` manually constructs a rounded border box so the title can be embedded in the top edge. Place it after the `const` block:

```go
// renderPane wraps content in a rounded border. width is the total output width
// including border chars. title may be empty. Content lines must already be
// truncated and padded to width-2.
func renderPane(content, title string, width int) string {
	if width <= 2 {
		return content
	}
	inner := width - 2 // visual width between the ╭ and ╮ chars

	b := func(s string) string { return borderSt.Render(s) }

	var top string
	if title == "" {
		top = b("╭" + strings.Repeat("─", inner) + "╮")
	} else {
		t := " " + title + " "
		tLen := len([]rune(t)) // title is always ASCII; rune len == visual width
		dashLen := inner - 1 - tLen
		if dashLen < 0 {
			dashLen = 0
		}
		top = b("╭─") + paneTitleSt.Render(t) + b(strings.Repeat("─", dashLen)+"╮")
	}
	bottom := b("╰" + strings.Repeat("─", inner) + "╯")

	lines := strings.Split(content, "\n")
	var sb strings.Builder
	sb.WriteString(top)
	for _, line := range lines {
		lw := lipgloss.Width(line)
		pad := ""
		if lw < inner {
			pad = strings.Repeat(" ", inner-lw)
		}
		sb.WriteString("\n" + b("│") + line + pad + b("│"))
	}
	sb.WriteString("\n" + bottom)
	return sb.String()
}
```

- [ ] **Step 3: Add `padRight` helper below `renderPane`**

```go
// padRight pads s with spaces on the right so lipgloss.Width(result) == width.
// If s is already >= width, it is returned unchanged.
func padRight(s string, width int) string {
	w := lipgloss.Width(s)
	if w >= width {
		return s
	}
	return s + strings.Repeat(" ", width-w)
}
```

- [ ] **Step 4: Verify it compiles**

```bash
go build ./...
```

Expected: no output, exit 0.

- [ ] **Step 5: Commit**

```bash
git add internal/tui/view.go
git commit -m "tui: add style palette, renderPane, and padRight helpers"
```

---

## Task 2: Restyle header, search bar, status, and help — fix height accounting

**Files:**
- Modify: `internal/tui/view.go`

- [ ] **Step 1: Update `renderHeader`**

Replace the existing `renderHeader` function:

```go
func renderHeader() string {
	return headerTitleStyle.Render("dredge") + headerSubStyle.Render(" vault browser")
}
```

- [ ] **Step 2: Update `renderSearchLine` — add `width` param, always-bordered**

Replace the existing `renderSearchLine` function:

```go
func renderSearchLine(m model, width int) string {
	var inner string
	if m.searchMode {
		inner = m.input.View()
	} else if m.query != "" {
		inner = searchPromptStyle.Render("/") + " " + m.query
	} else {
		inner = searchPromptStyle.Render("/") + " " + inactiveSt.Render("press / to search")
	}
	return renderPane(padRight(inner, width-2), "", width)
}
```

- [ ] **Step 3: Update `renderStatus` — colored dot**

Replace the existing `renderStatus` function:

```go
func renderStatus(m model, width int) string {
	var dot, msg string
	switch {
	case m.confirmDelete:
		dot = dotConfirmSt.Render("●")
		if entry, ok := m.selectedEntry(); ok {
			msg = fmt.Sprintf("Delete %s? y to confirm, esc to cancel", entry.ID)
		}
	case m.err != nil:
		dot = dotErrorSt.Render("●")
		msg = m.err.Error()
	default:
		dot = dotReadySt.Render("●")
		if m.status != "" {
			msg = m.status
		} else {
			msg = "ready"
		}
	}
	return truncate(dot+" "+msg, width)
}
```

- [ ] **Step 4: Update `renderHelp` — thin separator rule above bindings**

Replace the existing `renderHelp` function:

```go
func renderHelp(width int) string {
	sep := separatorSt.Render(strings.Repeat("─", width))

	bindings := [][2]string{
		{"/", "search"},
		{"↑↓", "move"},
		{"↵", "edit"},
		{"^A", "add"},
		{"^D", "delete"},
		{"q", "quit"},
	}
	parts := make([]string, len(bindings))
	for i, b := range bindings {
		parts[i] = helpKeySt.Render(b[0]) + " " + helpDescSt.Render(b[1])
	}
	return sep + "\n" + truncate(strings.Join(parts, "  "), width)
}
```

- [ ] **Step 5: Update `View()` — fix height and call `renderSearchLine` with width**

The search box is now 3 lines tall (top border + content + bottom border) instead of 1, and help is now 2 lines (separator + bindings). Non-body overhead: `1 + 3 + 1 + 2 = 7`. Replace the `View` method:

```go
func (m model) View() string {
	width := m.width
	if width <= 0 {
		width = 80
	}
	bodyHeight := -1
	if m.height > 0 {
		bodyHeight = m.height - 7 // header(1) + search_box(3) + status(1) + sep+help(2)
		if bodyHeight < 0 {
			bodyHeight = 0
		}
	}

	sections := []string{
		truncate(renderHeader(), width),
		renderSearchLine(m, width),
	}
	if body := renderBody(m, width, bodyHeight); body != "" {
		sections = append(sections, body)
	}
	sections = append(sections, renderStatus(m, width), renderHelp(width))

	view := strings.TrimRight(strings.Join(sections, "\n"), "\n")
	if m.height > 0 {
		return limitLines(view, m.height)
	}
	return view
}
```

- [ ] **Step 6: Run tests**

```bash
go test ./internal/tui/...
```

Expected: all tests pass (some view content tests may now fail if they relied on old text — we fix those in Task 4 after list/preview are restyled).

- [ ] **Step 7: Commit**

```bash
git add internal/tui/view.go
git commit -m "tui: restyle header, search bar, status, help; fix height accounting"
```

---

## Task 3: Restyle list entries and selection row

**Files:**
- Modify: `internal/tui/view.go`

- [ ] **Step 1: Update `renderListEntry` — add `selected bool` param, return colored output**

Replace the existing `renderListEntry` function:

```go
func renderListEntry(entry app.ItemEntry, selected bool) string {
	if entry.Item == nil {
		if selected {
			return selIDSt.Render(entry.ID)
		}
		return inactiveSt.Render(entry.ID)
	}

	var id, title string
	if selected {
		id = selIDSt.Render(entry.ID)
		title = selTitleSt.Render(entry.Item.Title)
	} else {
		id = inactiveSt.Render(entry.ID)
		title = inactiveSt.Render(entry.Item.Title)
	}

	var badge string
	if entry.Item.Type == storage.TypeBinary {
		badge = typeBadgeBinSt.Render("[bin]")
	} else {
		badge = typeBadgeTextSt.Render("[text]")
	}

	row := id + "  " + title + "  " + badge
	if len(entry.Item.Tags) > 0 {
		tagParts := make([]string, len(entry.Item.Tags))
		for i, t := range entry.Item.Tags {
			tagParts[i] = tagSt.Render("#" + t)
		}
		row += "  " + strings.Join(tagParts, " ")
	}
	return row
}
```

- [ ] **Step 2: Update `renderList` — use `renderPane`, selection highlight, inner width accounting**

Replace the existing `renderList` function:

```go
func renderList(m model, width, maxHeight int) string {
	if width <= 2 || maxHeight <= 2 {
		return ""
	}
	inner := width - 2
	contentHeight := maxHeight - 2

	var rows []string
	if len(m.entries) == 0 {
		if strings.TrimSpace(m.query) != "" {
			rows = append(rows, padRight(inactiveSt.Render(fmt.Sprintf("No results for %q", m.query)), inner))
		} else {
			rows = append(rows, padRight(inactiveSt.Render("Your vault is empty"), inner))
			rows = append(rows, padRight(inactiveSt.Render("Press ctrl+a to add your first item"), inner))
		}
	} else {
		start, end := visibleEntryRange(len(m.entries), m.selected, contentHeight)
		for i := start; i < end; i++ {
			entry := m.entries[i]
			var prefix string
			if i == m.selected {
				prefix = arrowSt.Render("▶") + " "
			} else {
				prefix = "  "
			}
			row := truncate(prefix+renderListEntry(entry, i == m.selected), inner)
			row = padRight(row, inner)
			if i == m.selected {
				row = selRowBgSt.Render(row)
			}
			rows = append(rows, row)
		}
	}

	for len(rows) < contentHeight {
		rows = append(rows, strings.Repeat(" ", inner))
	}

	title := "Items"
	if len(m.entries) > 0 {
		title = fmt.Sprintf("Items (%d)", len(m.entries))
	}
	return limitLines(renderPane(strings.Join(rows, "\n"), title, width), maxHeight)
}
```

- [ ] **Step 3: Run tests**

```bash
go test ./internal/tui/...
```

Expected: most pass; `TestViewKeepsSelectedItemVisible` will fail because it asserts `"> id00"` but the marker is now `"▶"`. We fix that next.

- [ ] **Step 4: Update `TestViewKeepsSelectedItemVisible` in `internal/tui/model_test.go`**

The test intent is to verify the selected item appears in the view. Change the assertion from `"> id00"` to `"id00"`:

```go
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
```

- [ ] **Step 5: Run tests again**

```bash
go test ./internal/tui/...
```

Expected: all pass.

- [ ] **Step 6: Commit**

```bash
git add internal/tui/view.go internal/tui/model_test.go
git commit -m "tui: restyle list entries with colors, selection highlight, and pane border"
```

---

## Task 4: Restyle preview pane + fix narrow-layout height split

**Files:**
- Modify: `internal/tui/view.go`

- [ ] **Step 1: Add `colorContentLine` helper above `renderPreview`**

```go
// colorContentLine styles KEY=value lines: the key name in green, rest unchanged.
func colorContentLine(line string, innerWidth int) string {
	if idx := strings.IndexByte(line, '='); idx > 0 {
		key := contentKeySt.Render(line[:idx])
		return truncate(key+line[idx:], innerWidth)
	}
	return truncate(line, innerWidth)
}
```

- [ ] **Step 2: Replace `renderPreview`**

```go
func renderPreview(m model, width, maxHeight int) string {
	if width <= 2 || maxHeight <= 2 {
		return ""
	}
	inner := width - 2
	contentHeight := maxHeight - 2

	var rows []string

	entry, ok := m.selectedEntry()
	if !ok {
		if strings.TrimSpace(m.query) != "" {
			rows = append(rows, padRight(inactiveSt.Render("No item selected"), inner))
		} else {
			rows = append(rows, padRight(inactiveSt.Render("Nothing to preview yet"), inner))
		}
	} else if entry.Item == nil {
		rows = append(rows, padRight(previewIDSt.Render(entry.ID), inner))
	} else {
		header := previewIDSt.Render(entry.ID) + "  " + selTitleSt.Render(entry.Item.Title)
		rows = append(rows, padRight(header, inner))
		rows = append(rows, strings.Repeat(" ", inner))

		label := func(k, v string) string {
			return padRight(previewLabelSt.Render(fmt.Sprintf("%-10s", k))+v, inner)
		}

		var typeVal string
		if entry.Item.Type == storage.TypeBinary {
			typeVal = typeBadgeBinSt.Render(string(entry.Item.Type))
		} else {
			typeVal = typeBadgeTextSt.Render(string(entry.Item.Type))
		}
		rows = append(rows, label("type", typeVal))

		if !entry.Item.Modified.IsZero() {
			rows = append(rows, label("modified", entry.Item.Modified.Format("2006-01-02 15:04")))
		}
		if len(entry.Item.Tags) > 0 {
			tagParts := make([]string, len(entry.Item.Tags))
			for i, t := range entry.Item.Tags {
				tagParts[i] = tagSt.Render("#" + t)
			}
			rows = append(rows, label("tags", strings.Join(tagParts, " ")))
		}

		if entry.Item.Type == storage.TypeBinary {
			// renderBinaryMetadata already starts with an empty line as a spacer
			for _, line := range renderBinaryMetadata(entry.Item) {
				rows = append(rows, padRight(inactiveSt.Render(line), inner))
			}
		} else {
			rows = append(rows, strings.Repeat(" ", inner))
			rows = append(rows, padRight(previewLabelSt.Render("content (read-only)"), inner))
			content := strings.TrimRight(entry.Item.Content.Text, "\n")
			if content == "" {
				rows = append(rows, padRight(inactiveSt.Render("(empty text item)"), inner))
			} else {
				for _, line := range strings.Split(content, "\n") {
					rows = append(rows, padRight(colorContentLine(line, inner), inner))
				}
			}
		}
	}

	for len(rows) < contentHeight {
		rows = append(rows, strings.Repeat(" ", inner))
	}

	content := strings.Join(rows[:min(len(rows), contentHeight)], "\n")
	return limitLines(renderPane(content, "Preview", width), maxHeight)
}
```

- [ ] **Step 3: Update `renderBody` narrow layout — remove the extra blank line between panes**

In the narrow layout, both panes now have visible borders that provide separation. Replace the `"\n\n"` join with `"\n"` and update the height split to account for the border overhead (`-5` instead of `-2`):

Find this block in `renderBody`:

```go
if maxHeight <= 2 {
    return renderList(m, width, maxHeight)
}

listHeight := (maxHeight - 2 + 1) / 2
previewHeight := maxHeight - 2 - listHeight
list := renderList(m, width, listHeight)
preview := renderPreview(m, width, previewHeight)
return limitLines(list+"\n\n"+preview, maxHeight)
```

Replace it with:

```go
// Each bordered pane needs >= 3 lines (top border + 1 content row + bottom border).
// With 1 newline separator between them, minimum body height for both panes is 7.
// Below that, show only the list.
if maxHeight <= 7 {
    return renderList(m, width, maxHeight)
}

listHeight := (maxHeight - 1 + 1) / 2
previewHeight := maxHeight - 1 - listHeight
list := renderList(m, width, listHeight)
preview := renderPreview(m, width, previewHeight)
return limitLines(list+"\n"+preview, maxHeight)
```

- [ ] **Step 4: Run all tests**

```bash
go test ./...
```

Expected: all pass.

- [ ] **Step 5: Commit**

```bash
git add internal/tui/view.go
git commit -m "tui: restyle preview pane; fix narrow-layout border height split"
```

---

## Task 5: Build, smoke-test, verify width constraints

**Files:** none (verification only)

- [ ] **Step 1: Build the binary**

```bash
go build -o /tmp/dredge-test ./cmd/dredge
```

Expected: exit 0, binary at `/tmp/dredge-test`.

- [ ] **Step 2: Run the full test suite**

```bash
go test ./...
```

Expected: all tests pass.

- [ ] **Step 3: Manually open the TUI**

```bash
/tmp/dredge-test tui
```

Verify visually:
- Header shows `dredge` in cyan followed by ` vault browser` in gray.
- Search bar is always enclosed in a rounded border, even before pressing `/`.
- List pane has a rounded border with `Items (N)` title in the top edge.
- Preview pane has a rounded border with `Preview` title in the top edge.
- The selected row has a blue-tint background fill spanning the full inner width.
- Inactive rows are gray; the selected row's ID and title are white/bold.
- Tags appear in purple (`#work`); type badges in yellow/orange (`[text]`/`[bin]`).
- `KEY=value` content lines show the key name in green.
- Status line shows a green `●` dot followed by the message.
- A thin `─────` rule separates status from the help line.
- Keybinding characters are dim; their descriptions are gray.
- Resize the terminal — layout adapts without corruption.

- [ ] **Step 4: Commit the binary removal (if any temp files)**

No commit needed — `/tmp/dredge-test` is outside the repo.
