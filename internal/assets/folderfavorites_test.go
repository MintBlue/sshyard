package assets

import (
	"path/filepath"
	"testing"
)

// TestFolderFavoritePersistence checks ownership, replacement, rollback and removal.
// @version v2026.12.24.001
func TestFolderFavoritePersistence(t *testing.T) {
	file := filepath.Join(t.TempDir(), "hosts.json")
	s, err := Open(file)
	if err != nil {
		t.Fatal(err)
	}
	h, err := s.Add(Host{Address: "box", User: "demo"})
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{"relative", "/tmp/\ncmd", "/tmp/\x1b", "/tmp/a\tb", "/tmp/\xff"} {
		if err := s.SetFolderFavorite(h.ID, FolderFavorite{Path: dir, Name: "bad"}, false); err == nil {
			t.Fatalf("accepted %q", dir)
		}
	}
	f := FolderFavorite{Path: "/srv/it's here", Name: "site", Note: "demo"}
	if err := s.SetFolderFavorite(h.ID, f, false); err != nil {
		t.Fatal(err)
	}
	f.Name = "web"
	if err := s.SetFolderFavorite(h.ID, f, false); err != nil {
		t.Fatal(err)
	}
	s, err = Open(file)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := s.Get(h.ID)
	if !got.Updated.Equal(h.Updated) {
		t.Fatal("favorite changed the connection timestamp")
	}
	if len(got.FolderFavorites) != 1 || got.FolderFavorites[0] != f {
		t.Fatal(got.FolderFavorites)
	}
	got.FolderFavorites[0].Name = "changed"
	s.path = filepath.Dir(file)
	if err := s.SetFolderFavorite(h.ID, f, true); err == nil {
		t.Fatal("write to directory succeeded")
	}
	if restored, ok := s.Snapshot().Hosts[0].FolderFavorite(f.Path); !ok || restored != f {
		t.Fatalf("lost shortcut on failure: %+v", restored)
	}
	s.path = file
	if err := s.SetFolderFavorite(h.ID, f, true); err != nil {
		t.Fatal(err)
	}
	if len(s.List()[0].FolderFavorites) != 0 {
		t.Fatal("shortcut not removed")
	}
}
