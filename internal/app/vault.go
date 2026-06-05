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

const (
	idLength     = 3
	maxIDRetries = 10
)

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
	updated.Size = item.Size
	updated.Mode = item.Mode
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
