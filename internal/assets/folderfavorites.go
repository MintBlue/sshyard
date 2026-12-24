package assets

import (
	"path"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// FolderFavorite names a remote folder on the SSH host that owns it.
type FolderFavorite struct {
	Path string `json:"path"`
	Name string `json:"name"`
	Note string `json:"note,omitempty"`
}

// ValidFolderPath checks that a remote path can be passed intact to an interactive shell.
// @version v2026.12.24.001
func ValidFolderPath(dir string) bool {
	return path.IsAbs(dir) && path.Clean(dir) == dir && utf8.ValidString(dir) && !strings.ContainsFunc(dir, unicode.IsControl)
}

// FolderFavorite finds the host's saved shortcut for dir.
// @version v2026.12.24.001
func (h Host) FolderFavorite(dir string) (FolderFavorite, bool) {
	for _, f := range h.FolderFavorites {
		if f.Path == dir {
			return f, true
		}
	}
	return FolderFavorite{}, false
}

// SetFolderFavorite saves or removes the shortcut identified by host and path.
// Copy before editing so a failed commit can restore the previous slice.
// Like SetFavorite, leave Updated alone so credential-based SSH pool keys stay valid.
// @version v2026.12.24.001
func (s *Store) SetFolderFavorite(id string, f FolderFavorite, remove bool) error {
	f.Name, f.Note = strings.TrimSpace(f.Name), strings.TrimSpace(f.Note)
	if !remove && (f.Name == "" || !ValidFolderPath(f.Path)) {
		return &FieldError{"folderFavorite", "invalid"}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.index(id)
	if i < 0 || !s.hosts[i].SSH() {
		return ErrNotFound
	}
	return s.commit(func() {
		h := &s.hosts[i]
		items := slices.Clone(h.FolderFavorites)
		if remove {
			h.FolderFavorites = slices.DeleteFunc(items, func(x FolderFavorite) bool { return x.Path == f.Path })
		} else {
			h.FolderFavorites = upsert(items, f, func(x FolderFavorite) string { return x.Path })
		}
	})
}
