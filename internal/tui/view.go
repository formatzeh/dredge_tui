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
		return renderList(m, width, -1) + "\n\n" + renderPreview(m, width, -1)
	}
	if maxHeight <= 2 {
		return renderList(m, width, maxHeight)
	}

	listHeight := (maxHeight - 2 + 1) / 2
	previewHeight := maxHeight - 2 - listHeight
	list := renderList(m, width, listHeight)
	preview := renderPreview(m, width, previewHeight)
	return limitLines(list+"\n\n"+preview, maxHeight)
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
	lines := []string{"Items"}
	if len(m.entries) == 0 {
		if strings.TrimSpace(m.query) != "" {
			return limitLines(joinBoundedLines(append(lines, fmt.Sprintf("No results for %q", m.query)), width), maxHeight)
		}
		return limitLines(joinBoundedLines(append(lines, "Your vault is empty", "Press ctrl+a to add your first item"), width), maxHeight)
	}

	start, end := visibleEntryRange(len(m.entries), m.selected, maxHeight-1)
	for i := start; i < end; i++ {
		entry := m.entries[i]
		marker := " "
		if i == m.selected {
			marker = ">"
		}
		lines = append(lines, truncate(fmt.Sprintf("%s %s", marker, renderListEntry(entry)), width))
	}
	return limitLines(joinBoundedLines(lines, width), maxHeight)
}

func renderListEntry(entry app.ItemEntry) string {
	if entry.Item == nil {
		return entry.ID
	}
	tags := ""
	if len(entry.Item.Tags) > 0 {
		tags = " #" + strings.Join(entry.Item.Tags, " #")
	}
	kind := "text"
	if entry.Item.Type == storage.TypeBinary {
		kind = "binary"
	}
	return fmt.Sprintf("%s %s [%s]%s", entry.ID, entry.Item.Title, kind, tags)
}

func renderPreview(m model, width, maxHeight int) string {
	lines := []string{"Preview"}
	entry, ok := m.selectedEntry()
	if !ok {
		if strings.TrimSpace(m.query) != "" {
			return limitLines(joinBoundedLines(append(lines, "No item selected"), width), maxHeight)
		}
		return limitLines(joinBoundedLines(append(lines, "Nothing to preview yet"), width), maxHeight)
	}
	if entry.Item == nil {
		return limitLines(joinBoundedLines(append(lines, entry.ID), width), maxHeight)
	}

	lines = append(lines,
		fmt.Sprintf("ID: %s", entry.ID),
		fmt.Sprintf("Title: %s", entry.Item.Title),
		fmt.Sprintf("Type: %s", entry.Item.Type),
	)
	if len(entry.Item.Tags) > 0 {
		lines = append(lines, "Tags: "+strings.Join(entry.Item.Tags, ", "))
	}
	if !entry.Item.Modified.IsZero() {
		lines = append(lines, "Modified: "+entry.Item.Modified.Format("2006-01-02 15:04"))
	}

	if entry.Item.Type == storage.TypeBinary {
		return limitLines(joinBoundedLines(append(lines, renderBinaryMetadata(entry.Item)...), width), maxHeight)
	}

	content := strings.TrimRight(entry.Item.Content.Text, "\n")
	if content == "" {
		content = "(empty text item)"
	}
	lines = append(lines, "", "Content (read-only):")
	for _, line := range strings.Split(content, "\n") {
		lines = append(lines, truncate(line, width))
	}
	return limitLines(joinBoundedLines(lines, width), maxHeight)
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

func joinBoundedLines(lines []string, width int) string {
	bounded := make([]string, 0, len(lines))
	for _, line := range lines {
		bounded = append(bounded, truncate(line, width))
	}
	return strings.Join(bounded, "\n")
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
