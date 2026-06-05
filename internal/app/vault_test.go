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
