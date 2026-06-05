# dredge TUI Design

## Summary

Build a Bubble Tea TUI for dredge as a searchable vault browser with editor-backed item actions. The first version focuses on daily use: find items, preview selected content, add a new entry, edit the selected entry, and delete the selected entry with confirmation.

The TUI should call shared application logic instead of duplicating command behavior. Add a small `internal/app` package for the operations the TUI needs, then keep broader CLI refactoring out of scope.

## Goals

- Add a `dredge tui` command, with `dredge ui` as an acceptable alias.
- Authenticate once on startup through the existing crypto/session path.
- Support starting unlocked through the existing global `--password` flag or `DREDGE_PASSWORD` environment variable.
- List all decrypted vault items sorted by modified time, newest first.
- Search loaded items live with `search.Search(items, query)` as the user types.
- Preview the selected item read-only in the TUI.
- Open editor-backed flows for add and edit.
- Delete the selected item only after inline confirmation.
- Adapt layout to terminal size changes without restarting.

## Non-Goals

- No in-TUI add form in the first version.
- No clipboard shortcut in the first version.
- No full command palette for every dredge command.
- No broad rewrite of existing CLI command handlers.
- No TUI-specific password flag.

## User Flow

On `dredge tui`, the existing CLI `Before` hook still handles vault override, password environment setup, session settings, self-healing, and initialization checks. The TUI then authenticates through the app layer, which calls `crypto.GetKeyWithVerification()`.

The main screen contains a list pane and a preview pane. The list shows item ID, title, tags, and binary/text distinction. The preview pane shows text content for text items and metadata for binary items.

Search is live and fuzzy. Pressing `/` focuses the search input. Every typed character immediately updates the visible results by calling `search.Search(items, query)` against the loaded in-memory items. Pressing `enter` is not required to run a search.

Key bindings:

- `up` / `down` or `k` / `j`: move selection.
- `/`: enter search mode and focus the live search input.
- `esc`: leave search mode or cancel delete confirmation.
- `enter`: open the selected item in the existing editor-backed edit flow.
- `ctrl+a`: add a new item by suspending the TUI, running the existing add/editor flow, then reloading.
- `ctrl+e`: edit the selected item by suspending the TUI, running the existing edit flow, then reloading.
- `ctrl+d`: ask for delete confirmation for the selected item.
- `y`: confirm deletion when confirmation is active.
- `q`: quit when not confirming deletion.

After add, edit, or delete, the TUI reloads the vault so the list, search results, and preview reflect disk state.

## Architecture

Add `internal/app` as a small service layer for TUI-facing vault operations. It should expose focused functions and types, not a large framework.

Suggested API shape:

```go
type Vault struct {
    key   []byte
    items map[string]*storage.Item
}

type ItemEntry struct {
    ID   string
    Item *storage.Item
}

func LoadVault() (*Vault, error)
func (v *Vault) Reload() error
func (v *Vault) List() []ItemEntry
func (v *Vault) Search(query string) []search.Result
func (v *Vault) AddViaEditor() error
func (v *Vault) EditViaEditor(id string) error
func (v *Vault) Delete(id string) error
```

`LoadVault` obtains the key with `crypto.GetKeyWithVerification()`, lists IDs with `storage.ListItemIDs()`, and reads items with `storage.ReadItem(id, key)`. Items that fail to decrypt are skipped, matching existing search/list behavior.

`AddViaEditor`, `EditViaEditor`, and `Delete` should reuse existing behavior where practical. If existing command handlers are too stdout-oriented, extract only the minimal logic needed into `internal/app` and leave the CLI handlers otherwise intact.

Add `internal/tui` for Bubble Tea code. The TUI model owns UI state only: dimensions, selected index, query text, search mode, delete confirmation state, status message, error message, and current entries/results. While search mode is active, each text input event updates `query`, recomputes results immediately, and clamps the selected index to the filtered result set.

The TUI should use Bubble Tea commands for blocking operations. Editor-backed actions should suspend or temporarily leave the alternate screen cleanly, run the editor-backed logic, then return and reload the vault.

## Responsive Layout

The model handles `tea.WindowSizeMsg` and stores the latest width and height. Rendering calculates list height, preview width, truncation, and help/status placement from those values each time.

Resize events must not reload vault data. They only update dimensions and trigger a re-render.

On narrow terminals, prefer a single-column layout with list above preview or a reduced preview. On wider terminals, use side-by-side list and preview panes.

## Error Handling

- Startup failures return an error to the CLI and exit non-zero.
- Runtime action failures appear in the TUI status area and remain visible until the next successful action or new error.
- Delete confirmation can be cancelled with `esc`.
- Empty vault state shows a friendly message and still allows `ctrl+a`.
- Live search with no results shows an empty result state without clearing the query.
- Binary items are not rendered as content; show metadata instead.

## Testing

Add tests around the app layer where behavior is deterministic:

- loading/listing order by modified time;
- searching through loaded items;
- reload after mutating operations where practical;
- skipping unreadable items without failing the whole load.

Add model-level tests for the TUI where practical:

- selection movement;
- search mode entry/exit;
- delete confirmation state transitions;
- `WindowSizeMsg` updates dimensions;
- empty-list behavior does not panic.

Avoid brittle tests that depend on a real terminal or real editor process. Keep those boundaries thin and verify with `go test ./...` plus manual smoke testing of `dredge tui`.
