# dredge TUI — Visual Redesign

## Summary

Redesign `internal/tui/view.go` to replace the current plain-text rendering with a polished "Clean Borders" visual style using lipgloss. All changes are confined to the view layer — no model logic, no app layer, no command changes.

## Visual Style

### Header

`dredge` rendered in cyan bold, ` vault browser` in plain gray. No border. Sits at the very top of the screen.

### Search Bar

Always-visible rounded lipgloss border (`╭╮╰╯│`) regardless of focus state. Full terminal width. Interior content:

- At rest: `/ press / to search` — `/` in blue, rest in dim gray
- Focused: the live `textinput` component (existing behavior)

### List Pane

Rounded lipgloss border. Title `Items` (with item count when non-zero, e.g. `Items (4)`) embedded in the top border via lipgloss title positioning.

Row rendering per entry:

- **Selected row**: full-width blue-tint background (`lipgloss.Color("#1c2d42")`), `▶` arrow in blue
- **Inactive rows**: gray text, space in place of arrow
- **ID**: white bold on selected row, gray otherwise
- **Title**: white on selected row, gray otherwise
- **Type badge**: `[text]` in yellow, `[bin]` in orange
- **Tags**: each tag in purple, e.g. `#work`

### Preview Pane

Rounded lipgloss border. Title `Preview` embedded in the top border.

- Selected item ID: cyan bold
- Metadata labels (`Type`, `Modified`, `Tags`): dim gray
- Metadata values: default color (white)
- Tags line: purple
- Content section header: `Content (read-only):` in dim gray
- Content key names (left of `=`): green; rest of line: default

For binary items, metadata section replaces content section with the same label/value style.

### Status Line

`●` dot followed by the status message. Dot color:

- Green: ready or success message
- Red: error state
- Yellow: delete confirmation active

### Separator + Help Line

A thin `───` rule (dim) above the help line.

Help line: keybinding characters in dim, their descriptions in gray. Separated by two spaces.

Example: `/ search  ↑↓ move  ↵ edit  ^A add  ^D delete  q quit`

## Layout

### Wide (> 100 columns)

Side-by-side: list pane at fixed ~40 cols, preview pane fills remaining width. Both bordered. The 2-char border on each side must be factored into content width calculations (subtract 4 from available width per pane for left+right border padding).

### Narrow (≤ 100 columns)

Stacked: list pane full-width on top, preview pane full-width below. Both bordered. Height split as before.

## Implementation Scope

- **`internal/tui/view.go`**: all rendering changes live here
- Define lipgloss styles as package-level `var` declarations at the top of the file
- No changes to `model.go`, `run.go`, or any file outside `internal/tui/`
- Existing `truncate`, `limitLines`, `visibleEntryRange`, `joinBoundedLines` helpers remain; border width must be accounted for when passing `width` to these helpers (subtract border insets before truncating content)

## Colors

| Element | Color |
|---|---|
| Header title | `#79c0ff` (cyan) |
| Search prompt `/` | `#58a6ff` (blue) |
| Selection arrow `▶` | `#58a6ff` (blue) |
| Selected row background | `#1c2d42` |
| Type badge `text` | `#e3b341` (yellow) |
| Type badge `bin` | `#d29922` (orange) |
| Tags | `#bc8cff` (purple) |
| Content key names | `#56d364` (green) |
| Preview item ID | `#79c0ff` (cyan) |
| Status dot ready | `#56d364` (green) |
| Status dot error | `#f85149` (red) |
| Status dot confirm | `#e3b341` (yellow) |
| Dim labels / borders | `#484f58` |
| Inactive row text | `#8b949e` (gray) |
