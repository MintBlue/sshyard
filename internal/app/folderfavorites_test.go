package app

import (
	"bufio"
	"io"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Licoy/sshyard/internal/assets"
	"github.com/Licoy/sshyard/internal/layout"
	"github.com/Licoy/sshyard/internal/session"
	"github.com/Licoy/sshyard/internal/sftpsvc"
	"github.com/Licoy/sshyard/internal/sshtest"
	"github.com/Licoy/sshyard/locales"
	"golang.org/x/crypto/ssh"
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
// @version v2026.12.24.002
// @reason Verify that the favorite context menu opens one named shell and preserves the original tab.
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
		tt.Frame()
		if err := tt.RightClick(f.Name); err != nil {
			t.Fatal(err)
		}
		if err := chooseMenu(a, tt, m.Connect()); err != nil {
			t.Fatal(err)
		}
		cn := a.focused()
		if got := a.tabLabel(a.ws.ActiveTab()); got != "box · site" || a.ws.Tabs[0].Title != "" {
			t.Fatalf("unexpected favorite or original title: %q, %q", got, a.ws.Tabs[0].Title)
		}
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
// @version v2026.12.24.002
// @reason Exercise a single favorite terminal changing directory after the initial probes fail.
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
	var ready atomic.Bool
	srv := startMetricSrv(t, func(ch ssh.Channel, cmd string) int {
		if ready.Load() && strings.HasPrefix(cmd, "sh -c ") && strings.Contains(cmd, session.TagEnv) && strings.Contains(cmd, "/fd/0") {
			io.WriteString(ch, other+"\n")
			return 0
		}
		return x.run(ch, cmd)
	})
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
	waitFor(t, tt, "initial probes exhausted", func() bool {
		tt.Advance(probeEvery)
		return tc.probe == probeFailed
	})
	ready.Store(true)
	if err := tc.s.Send([]byte("cd ../other\r")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Advance(probeAfterEnter)
	waitFor(t, tt, "followed the favorite shell's cd without OSC 7", func() bool {
		return tc.cwd == other && fc.fs.remote.dir == other
	})
	a.listRemote(&fc.fs.remote, root)
	waitFor(t, tt, "manual navigation", func() bool { return fc.fs.remote.dir == root })
	tc.s.Term.WriteString("\x1b]7;file://" + f.Path + "\x07")
	waitFor(t, tt, "shell report takes precedence over probe", func() bool { return fc.fs.remote.dir == f.Path })
	tc.s.Term.WriteString("\x1b]7;file://" + root + "\x07")
	waitFor(t, tt, "live folder after favorite", func() bool { return fc.fs.remote.dir == root })
	a.ToggleFiles()
	a.ToggleFiles()
	fc = a.tabPane(a.ws.ActiveTab(), layout.Files)
	waitFor(t, tt, "reopened at live folder", func() bool {
		return fc != nil && fc.fs.remote.client != nil && fc.fs.remote.dir == root
	})
}

// TestFolderFavoriteDoubleClick exercises the sidebar gesture with a server
// that can report a directory only when its connection has one terminal.
// @version v2026.12.24.001
// @version v2026.12.24.002
// @reason Check the double-click title when the Files pane takes focus.
func TestFolderFavoriteDoubleClick(t *testing.T) {
	skipWindowsSFTP(t)
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	f := assets.FolderFavorite{Name: "offline", Path: filepath.Join(root, "docker_offline")}
	write(t, filepath.Join(f.Path, "image"), "x")
	var shells atomic.Int32
	var cwd atomic.Value
	cwd.Store(root)
	x := &returnExec{shell: "/bin/bash", home: root}
	srv := startMetricSrv(t, func(ch ssh.Channel, cmd string) int {
		if strings.HasPrefix(cmd, "sh -c ") && strings.Contains(cmd, "/fd/0") && shells.Load() == 1 {
			io.WriteString(ch, cwd.Load().(string)+"\n")
			return 0
		}
		return x.run(ch, cmd)
	})
	srv.RefuseEnv = true
	srv.SFTPRoot = root
	srv.Shell = func(ch ssh.Channel, _ sshtest.PTY, _ <-chan sshtest.PTY) int {
		shells.Add(1)
		r := bufio.NewReader(ch)
		for {
			io.WriteString(ch, "$ ")
			line, err := r.ReadString('\r')
			if err != nil {
				return 0
			}
			switch strings.TrimSpace(line) {
			case "cd " + session.ShellQuote(f.Path):
				cwd.Store(f.Path)
			case "cd ..":
				cwd.Store(filepath.Dir(cwd.Load().(string)))
			}
		}
	}
	a, tt := newTestApp(t)
	h := addHost(t, a, srv, "box", "secret")
	a.known.Add(srv.Addr, srv.HostKey.PublicKey())
	h.CwdFollow = true
	if _, err = a.store.Update(h); err != nil {
		t.Fatal(err)
	}
	if err = a.store.SetFolderFavorite(h.ID, f, false); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	mustClick(t, tt, f.Name)
	if a.selected != "folder:"+h.ID+":"+f.Path || len(a.ws.Tabs) != 0 || len(a.conns) != 0 {
		t.Fatalf("first click selected %q and opened %d tabs", a.selected, len(a.ws.Tabs))
	}
	mustClick(t, tt, f.Name)
	tc := a.focused()
	if len(a.ws.Tabs) != 1 || tc == nil || tc.kind != layout.Terminal {
		t.Fatalf("double click opened %d tabs", len(a.ws.Tabs))
	}
	waitFor(t, tt, "favorite cd", func() bool { return cwd.Load() == f.Path })
	a.ToggleFiles()
	fc := a.tabPane(a.ws.ActiveTab(), layout.Files)
	waitFor(t, tt, "Files following favorite shell", func() bool {
		tt.Advance(probeAfterEnter)
		return fc != nil && fc.fs.remote.client != nil && fc.fs.remote.dir == f.Path && tc.cwd == f.Path
	})
	if got := a.tabLabel(a.ws.ActiveTab()); got != "box · offline" {
		t.Fatalf("favorite title changed when opening Files: %q", got)
	}
	if err := tc.s.Send([]byte("cd ..\r")); err != nil {
		t.Fatal(err)
	}
	waitFor(t, tt, "Files following cd ..", func() bool {
		tt.Advance(probeAfterEnter)
		return cwd.Load() == root && tc.cwd == root && fc.fs.remote.dir == root
	})
	if shells.Load() != 1 {
		t.Fatalf("started %d shells", shells.Load())
	}
	tt.Advance(time.Second)
	mustClick(t, tt, f.Name)
	if len(a.ws.Tabs) != 1 {
		t.Fatal("clicking an already selected favorite opened a shell")
	}
	mustClick(t, tt, f.Name)
	if len(a.ws.Tabs) != 2 || a.focused() == tc {
		t.Fatal("a later double click should open a new shell")
	}
}
