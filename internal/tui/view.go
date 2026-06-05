package tui

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/lipgloss"

	"github.com/DeprecatedLuar/dredge-cargo/internal/app"
	"github.com/DeprecatedLuar/dredge-cargo/internal/storage"
)

const wideLayoutWidth = 100

const ellipsis = "…"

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
		maxTitleVisual := inner - 1
		if lipgloss.Width(t) > maxTitleVisual {
			t = truncate(t, maxTitleVisual)
		}
		tLen := lipgloss.Width(t)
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

// padRight pads s with spaces on the right so lipgloss.Width(result) == width.
// If s is already >= width, it is returned unchanged.
func padRight(s string, width int) string {
	w := lipgloss.Width(s)
	if w >= width {
		return s
	}
	return s + strings.Repeat(" ", width-w)
}

var (
	// header
	headerTitleSt = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#79c0ff"))
	headerSubSt   = lipgloss.NewStyle().Foreground(lipgloss.Color("#8b949e"))

	// search bar
	searchPromptSt = lipgloss.NewStyle().Foreground(lipgloss.Color("#58a6ff"))

	// pane borders and titles
	borderSt    = lipgloss.NewStyle().Foreground(lipgloss.Color("#30363d"))
	paneTitleSt = lipgloss.NewStyle().Foreground(lipgloss.Color("#f0f6fc"))

	// list rows
	arrowSt         = lipgloss.NewStyle().Foreground(lipgloss.Color("#58a6ff"))
	selIDSt         = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#f0f6fc"))
	selTitleSt      = lipgloss.NewStyle().Foreground(lipgloss.Color("#f0f6fc"))
	inactiveSt      = lipgloss.NewStyle().Foreground(lipgloss.Color("#8b949e"))
	typeBadgeTextSt = lipgloss.NewStyle().Foreground(lipgloss.Color("#e3b341"))
	typeBadgeBinSt  = lipgloss.NewStyle().Foreground(lipgloss.Color("#d29922"))
	tagSt           = lipgloss.NewStyle().Foreground(lipgloss.Color("#bc8cff"))

	// preview
	previewIDSt    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#79c0ff"))
	previewLabelSt = lipgloss.NewStyle().Foreground(lipgloss.Color("#484f58"))
	contentKeySt   = lipgloss.NewStyle().Foreground(lipgloss.Color("#56d364"))

	// status
	dotReadySt   = lipgloss.NewStyle().Foreground(lipgloss.Color("#56d364"))
	dotErrorSt   = lipgloss.NewStyle().Foreground(lipgloss.Color("#f85149"))
	dotConfirmSt = lipgloss.NewStyle().Foreground(lipgloss.Color("#e3b341"))

	// help bar
	helpKeySt   = lipgloss.NewStyle().Foreground(lipgloss.Color("#484f58"))
	helpDescSt  = lipgloss.NewStyle().Foreground(lipgloss.Color("#8b949e"))
	separatorSt = lipgloss.NewStyle().Foreground(lipgloss.Color("#30363d"))
)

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

func renderHeader() string {
	return headerTitleSt.Render("dredge") + headerSubSt.Render(" vault browser")
}

func renderSearchLine(m model, width int) string {
	var inner string
	if m.searchMode {
		inner = m.input.View()
	} else if m.query != "" {
		inner = searchPromptSt.Render("/") + " " + m.query
	} else {
		inner = searchPromptSt.Render("/") + " " + inactiveSt.Render("press / to search")
	}
	return renderPane(padRight(inner, width-2), "", width)
}

func renderBody(m model, width, maxHeight int) string {
	if width > wideLayoutWidth {
		list := renderList(m, paneWidth(width, false), maxHeight)
		preview := renderPreview(m, paneWidth(width, true), maxHeight)
		return limitLines(lipgloss.JoinHorizontal(lipgloss.Top, list, "  ", preview), maxHeight)
	}

	if maxHeight < 0 {
		return renderList(m, width, -1) + "\n" + renderPreview(m, width, -1)
	}
	// Preview appears when bodyHeight >= 7 (2×3-line bordered panes + 1 separator).
	// Below that threshold, only the list is shown.
	if maxHeight < 7 {
		return renderList(m, width, maxHeight)
	}

	listHeight := maxHeight / 2
	previewHeight := maxHeight - 1 - listHeight
	list := renderList(m, width, listHeight)
	preview := renderPreview(m, width, previewHeight)
	return limitLines(list+"\n"+preview, maxHeight)
}

func paneWidth(width int, preview bool) int {
	if width <= wideLayoutWidth {
		return width
	}
	if preview {
		return width - 42
	}
	return 40
}

func renderList(m model, width, maxHeight int) string {
	if width <= 2 || (maxHeight >= 0 && maxHeight <= 2) {
		return ""
	}
	inner := width - 2
	contentHeight := maxHeight - 2
	if maxHeight < 0 {
		contentHeight = -1
	}

	var rows []string
	if len(m.entries) == 0 {
		if strings.TrimSpace(m.query) != "" {
			rows = append(rows, padRight(inactiveSt.Render(fmt.Sprintf("No results for %q", m.query)), inner))
		} else {
			rows = append(rows, padRight(inactiveSt.Render("Your vault is empty"), inner))
			rows = append(rows, padRight(inactiveSt.Render("Press ctrl+a to add your first item"), inner))
		}
	} else {
		selBg := lipgloss.Color("#1c2d42")
		start, end := visibleEntryRange(len(m.entries), m.selected, contentHeight)
		for i := start; i < end; i++ {
			entry := m.entries[i]
			var prefix string
			if i == m.selected {
				prefix = arrowSt.Background(selBg).Render("▶") + lipgloss.NewStyle().Background(selBg).Render(" ")
			} else {
				prefix = "  "
			}
			row := truncate(prefix+renderListEntry(entry, i == m.selected, selBg), inner)
			row = padRight(row, inner)
			rows = append(rows, row)
		}
	}

	if contentHeight >= 0 {
		for len(rows) < contentHeight {
			rows = append(rows, strings.Repeat(" ", inner))
		}
	}

	title := "Items"
	if len(m.entries) > 0 {
		title = fmt.Sprintf("Items (%d)", len(m.entries))
	}
	return limitLines(renderPane(strings.Join(rows, "\n"), title, width), maxHeight)
}

func renderListEntry(entry app.ItemEntry, selected bool, selBg lipgloss.TerminalColor) string {
	spacer := "  "
	if selected {
		spacer = lipgloss.NewStyle().Background(selBg).Render("  ")
	}

	if entry.Item == nil {
		if selected {
			return selIDSt.Background(selBg).Render(entry.ID)
		}
		return inactiveSt.Render(entry.ID)
	}

	var id, title string
	if selected {
		id = selIDSt.Background(selBg).Render(entry.ID)
		title = selTitleSt.Background(selBg).Render(entry.Item.Title)
	} else {
		id = inactiveSt.Render(entry.ID)
		title = inactiveSt.Render(entry.Item.Title)
	}

	var badge string
	if entry.Item.Type == storage.TypeBinary {
		if selected {
			badge = typeBadgeBinSt.Background(selBg).Render("[bin]")
		} else {
			badge = typeBadgeBinSt.Render("[bin]")
		}
	} else {
		if selected {
			badge = typeBadgeTextSt.Background(selBg).Render("[text]")
		} else {
			badge = typeBadgeTextSt.Render("[text]")
		}
	}

	row := id + spacer + title + spacer + badge
	if len(entry.Item.Tags) > 0 {
		tagParts := make([]string, len(entry.Item.Tags))
		for i, t := range entry.Item.Tags {
			if selected {
				tagParts[i] = tagSt.Background(selBg).Render("#" + t)
			} else {
				tagParts[i] = tagSt.Render("#" + t)
			}
		}
		row += spacer + strings.Join(tagParts, " ")
	}
	return row
}

// colorContentLine styles KEY=value lines: the key name in green, rest unchanged.
func colorContentLine(line string, innerWidth int) string {
	if idx := strings.IndexByte(line, '='); idx > 0 {
		key := contentKeySt.Render(line[:idx])
		return truncate(key+line[idx:], innerWidth)
	}
	return truncate(line, innerWidth)
}

func renderPreview(m model, width, maxHeight int) string {
	if width <= 2 || (maxHeight >= 0 && maxHeight <= 2) {
		return ""
	}
	inner := width - 2
	contentHeight := maxHeight - 2
	if maxHeight < 0 {
		contentHeight = -1
	}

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
			line := previewLabelSt.Render(fmt.Sprintf("%-10s", k)) + v
			return padRight(truncate(line, inner), inner)
		}

		var typeVal string
		if entry.Item.Type == storage.TypeBinary {
			typeVal = typeBadgeBinSt.Render(string(entry.Item.Type))
		} else {
			typeVal = typeBadgeTextSt.Render(string(entry.Item.Type))
		}
		rows = append(rows, label("Type", typeVal))

		if !entry.Item.Modified.IsZero() {
			rows = append(rows, label("Modified", entry.Item.Modified.Format("2006-01-02 15:04")))
		}
		if len(entry.Item.Tags) > 0 {
			tagParts := make([]string, len(entry.Item.Tags))
			for i, t := range entry.Item.Tags {
				tagParts[i] = tagSt.Render("#" + t)
			}
			rows = append(rows, label("Tags", strings.Join(tagParts, " ")))
		}

		if entry.Item.Type == storage.TypeBinary {
			// renderBinaryMetadata already starts with an empty line as a spacer
			for _, line := range renderBinaryMetadata(entry.Item) {
				rows = append(rows, padRight(inactiveSt.Render(truncate(line, inner)), inner))
			}
		} else {
			rows = append(rows, strings.Repeat(" ", inner))
			rows = append(rows, padRight(previewLabelSt.Render("Content (read-only):"), inner))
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

	if contentHeight >= 0 {
		for len(rows) < contentHeight {
			rows = append(rows, strings.Repeat(" ", inner))
		}
		rows = rows[:min(len(rows), contentHeight)]
	}

	content := strings.Join(rows, "\n")
	return limitLines(renderPane(content, "Preview", width), maxHeight)
}

func visibleEntryRange(length, selected, available int) (int, int) {
	if length <= 0 {
		return 0, 0
	}
	if available < 0 || available >= length {
		return 0, length
	}
	if available == 0 {
		return 0, 0
	}

	start := selected - available + 1
	if start < 0 {
		start = 0
	}
	end := start + available
	if end > length {
		end = length
		start = max(0, end-available)
	}
	return start, end
}

func renderBinaryMetadata(item *storage.Item) []string {
	lines := []string{"", "Binary metadata:"}
	if item.Filename != "" {
		lines = append(lines, "Filename: "+item.Filename)
	}
	if item.Size != nil {
		lines = append(lines, fmt.Sprintf("Size: %d bytes", *item.Size))
	}
	if item.Mode != nil {
		lines = append(lines, fmt.Sprintf("Mode: %#o", *item.Mode))
	}
	if item.Filename == "" && item.Size == nil && item.Mode == nil {
		lines = append(lines, "No file metadata stored")
	}
	return lines
}

func renderStatus(m model, width int) string {
	var dot, msg string
	switch {
	case m.confirmDelete:
		dot = dotConfirmSt.Render("●")
		if entry, ok := m.selectedEntry(); ok {
			msg = fmt.Sprintf("Delete %s? y to confirm, esc to cancel", entry.ID)
		} else {
			msg = m.status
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

func renderHelp(width int) string {
	sep := separatorSt.Render(strings.Repeat("─", width))

	bindings := [][2]string{
		{"/", "search"},
		{"^U", "clear"},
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

func truncate(s string, width int) string {
	if width <= 0 {
		return ""
	}
	if lipgloss.Width(s) <= width {
		return s
	}
	ellipsisWidth := lipgloss.Width(ellipsis)
	if width <= ellipsisWidth {
		return ellipsis
	}

	limit := width - ellipsisWidth
	var b strings.Builder
	for len(s) > 0 {
		r, size := utf8.DecodeRuneInString(s)
		if r == utf8.RuneError && size == 0 {
			break
		}
		next := b.String() + string(r)
		if lipgloss.Width(next) > limit {
			break
		}
		b.WriteRune(r)
		s = s[size:]
	}
	return b.String() + ellipsis
}

func limitLines(s string, max int) string {
	if max < 0 {
		return s
	}
	if max == 0 {
		return ""
	}
	lines := strings.Split(s, "\n")
	if len(lines) <= max {
		return s
	}
	return strings.Join(lines[:max], "\n")
}
