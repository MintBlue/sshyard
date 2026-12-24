package app

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/Licoy/sshyard/internal/assets"
	"github.com/Licoy/sshyard/internal/layout"
	"github.com/Licoy/sshyard/internal/sftpsvc"
	"github.com/Licoy/sshyard/locales"
)

// TestFolderFavoriteAction exercises the folder menu handler and edits the same favorite.
// @version v2026.12.24.001
func TestFolderFavoriteAction(t *testing.T) {
	a, _ := newTestApp(t)
	m := locales.In("en")
	h, err := a.store.Add(assets.Host{Address: "box", User: "demo"})
	if err != nil {
		t.Fatal(err)
	}
	cn, err := a.makeConn(h.ID, layout.Files, 0)
	if err != nil {
		t.Fatal(err)
	}
	s := &cn.fs.remote.sideList
	s.show("/srv", []sftpsvc.Entry{{Name: "app", IsDir: true}})
	s.only(0)
	for _, e := range a.fileEntries(cn, true, m) {
		if e.Label == m.AddFavorite() && !e.Disabled {
			e.Do()
		}
	}
	f := a.folderForm
	if f == nil || f.item.Path != "/srv/app" || f.item.Name != "app" {
		t.Fatalf("draft: %+v", f)
	}
	f.item.Name = "  "
	a.saveFolderFavorite(f, m)
	if !f.open || f.err == "" {
		t.Fatal("empty name accepted")
	}
	f.item.Name, f.item.Note = "project", "live"
	a.saveFolderFavorite(f, m)
	if f.open {
		t.Fatal(f.err)
	}
	for _, e := range a.fileEntries(cn, true, m) {
		if e.Label == m.EditFolderFavorite() {
			e.Do()
		}
	}
	if a.folderForm == f || !a.folderForm.editing || a.folderForm.item != f.item {
		t.Fatal("did not reopen saved shortcut")
	}
}

// TestFolderFavoriteShell checks new SSH tabs, literal quoting and isolation from host defaults.
// @version v2026.12.24.001
func TestFolderFavoriteShell(t *testing.T) {
	x := &returnExec{shell: "/bin/bash", home: "/home/demo"}
	srv := startMetricSrv(t, x.run)
	a, tt := newTestApp(t)
	original := connected(t, a, tt, srv)
	h := original.host
	h.TerminalDir, h.Tmux, h.Startup = "/default", "work", true
	if _, err := a.store.Update(h); err != nil {
		t.Fatal(err)
	}
	f := assets.FolderFavorite{Path: "/srv/it's here", Name: "site"}
	if err := a.store.SetFolderFavorite(h.ID, f, false); err != nil {
		t.Fatal(err)
	}
	m := locales.In("en")
	n := len(a.ws.Tabs)
	for i := 1; i <= 2; i++ {
		a.openFolderFavorite(h.ID, f.Path, m)
		cn := a.focused()
		if len(a.ws.Tabs) != n+i || cn == original || cn.kind != layout.Terminal || cn.host.Startup || cn.start.startup || cn.start.host != "" {
			t.Fatal("expected an independent shell")
		}
		waitFor(t, tt, "quoted cd", func() bool { return strings.Contains(cn.s.Term.ScreenText(), "you said: cd '/srv/it'\\''s here'") })
		if strings.Contains(cn.s.Term.ScreenText(), "/default") {
			t.Fatal("also changed to host default")
		}
	}
	saved, _ := a.store.Get(h.ID)
	if saved.TerminalDir != h.TerminalDir || saved.Tmux != h.Tmux || !saved.Startup || strings.Contains(original.s.Term.ScreenText(), "you said: cd") {
		t.Fatal("host defaults or original session changed")
	}
	if err := a.store.SetFolderFavorite(h.ID, f, true); err != nil {
		t.Fatal(err)
	}
	a.openFolderFavorite(h.ID, f.Path, m)
	if len(a.ws.Tabs) != n+2 {
		t.Fatal("opened removed favorite")
	}
}

// TestFolderFavoriteFiles opens Files from the rail without a shell directory
// report, then checks that a real report takes precedence over the shortcut.
// @version v2026.12.24.001
func TestFolderFavoriteFiles(t *testing.T) {
	skipWindowsSFTP(t)
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	f := assets.FolderFavorite{Name: "offline", Path: filepath.Join(root, "docker_offline")}
	other := filepath.Join(root, "other")
	write(t, filepath.Join(f.Path, "image"), "x")
	write(t, filepath.Join(other, "next"), "y")
	x := &returnExec{shell: "/bin/bash", home: root}
	srv := startMetricSrv(t, x.run)
	srv.SFTPRoot = root
	a, tt := newTestApp(t)
	h := addHost(t, a, srv, "box", "secret")
	a.known.Add(srv.Addr, srv.HostKey.PublicKey())
	h.CwdFollow, h.RemoteDir = true, other
	if _, err := a.store.Update(h); err != nil {
		t.Fatal(err)
	}
	if err := a.store.SetFolderFavorite(h.ID, f, false); err != nil {
		t.Fatal(err)
	}
	a.openFolderFavorite(h.ID, f.Path, locales.In("en"))
	tc := a.focused()
	waitFor(t, tt, "shell with no cwd report", func() bool {
		return strings.Contains(tc.s.Term.ScreenText(), "you said: cd")
	})
	a.ToggleFiles()
	fc := a.tabPane(a.ws.ActiveTab(), layout.Files)
	if fc == nil {
		t.Fatal("missing Files pane")
	}
	waitFor(t, tt, "first listing without a directory report", func() bool {
		return fc.fs.remote.client != nil
	})
	if tc.cwd != "" || fc.fs.remote.dir != f.Path {
		t.Fatalf("reported %q, listed %q, want favorite %q", tc.cwd, fc.fs.remote.dir, f.Path)
	}
	a.listRemote(&fc.fs.remote, root)
	waitFor(t, tt, "manual navigation", func() bool { return fc.fs.remote.dir == root })
	tc.s.Term.WriteString("\x1b]7;file://" + other + "\x07")
	waitFor(t, tt, "live folder after favorite", func() bool { return fc.fs.remote.dir == other })
	a.ToggleFiles()
	a.ToggleFiles()
	fc = a.tabPane(a.ws.ActiveTab(), layout.Files)
	waitFor(t, tt, "reopened at live folder", func() bool {
		return fc != nil && fc.fs.remote.client != nil && fc.fs.remote.dir == other
	})
}
