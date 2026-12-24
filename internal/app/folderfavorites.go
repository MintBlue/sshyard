package app

import (
	"path"
	"strings"

	"github.com/Licoy/sshyard/internal/assets"
	"github.com/Licoy/sshyard/internal/icons"
	"github.com/Licoy/sshyard/internal/layout"
	"github.com/Licoy/sshyard/internal/theme"
	"github.com/Licoy/sshyard/locales"
	"github.com/egoist/mygo/ui"
)

// folderFavoriteForm keeps the target fixed while the user edits its name and note.
type folderFavoriteForm struct {
	host          string
	item          assets.FolderFavorite
	open, editing bool
	hold          focusHold
	err           string
}

// folderFavoriteEntry adds a new shortcut or edits the one already saved for dir.
// @version v2026.12.24.001
func (a *App) folderFavoriteEntry(h assets.Host, dir string, m locales.Messages) menuEntry {
	f, saved := h.FolderFavorite(dir)
	label := m.AddFavorite()
	if saved {
		label = m.EditFolderFavorite()
	} else {
		f = assets.FolderFavorite{Path: dir, Name: path.Base(dir)}
	}
	return menuEntry{Icon: icons.Star, Label: label, Disabled: !assets.ValidFolderPath(dir), Do: func() {
		a.folderForm = &folderFavoriteForm{host: h.ID, item: f, open: true, editing: saved}
	}}
}

// saveFolderFavorite keeps the draft on failure and reveals the owning host on success.
// @version v2026.12.24.001
func (a *App) saveFolderFavorite(f *folderFavoriteForm, m locales.Messages) {
	if strings.TrimSpace(f.item.Name) == "" {
		f.err = m.RequiredField(m.FieldName())
		return
	}
	if err := a.store.SetFolderFavorite(f.host, f.item, false); err != nil {
		f.err = m.FolderFavoriteSaveFailed()
		return
	}
	f.open = false
	*a.section("folders:" + f.host) = true
	if !f.editing {
		a.locateHost(f.host)
	}
}

// folderFavoriteView presents the same sheet from Files and the sidebar.
// @version v2026.12.24.001
func (a *App) folderFavoriteView(c *ui.Context, m locales.Messages) {
	f := a.folderForm
	if f == nil {
		return
	}
	tok := currentTokens(c)
	sheet(ui.Modal(c.Key("folderFavorite"), &f.open, func() {
		ui.Column(c).Gap(theme.Space(4)).Width(400).Children(func() {
			title := m.AddFavorite()
			if f.editing {
				title = m.EditFolderFavorite()
			}
			sheetTitle(c, title)
			ui.Text(c, a.hostLabel(f.host)+" · "+a.pv(f.item.Path)).FontSize(theme.Footnote).TextColor(tok.TextMuted)
			submit := false
			ui.Form(c, func() {
				ui.Field(c, m.FieldName(), func() {
					in := formTextInput(c.Key("name"), &f.item.Name).AutoFocus()
					f.hold.apply(c, f, in)
					submit = in.Submitted()
				})
				ui.Field(c, m.FieldNote(), func() {
					in := formTextInput(c.Key("note"), &f.item.Note)
					submit = submit || in.Submitted()
				})
			})
			if f.err != "" {
				ui.Text(c, f.err).FontSize(theme.Footnote).TextColor(tok.Danger)
			}
			ui.Row(c).Gap(theme.Space(2)).Children(func() {
				ui.Spacer(c)
				if pill(c, m.Cancel(), false, false, false) {
					f.open = false
				}
				if pill(c, m.Save(), true, false, false) || submit {
					a.saveFolderFavorite(f, m)
				}
			})
		})
	}), tok)
	if !f.open {
		a.folderForm = nil
	}
}

// folderFavoriteItems draws the host's child rows and handles their shortcuts.
// @version v2026.12.24.001
// @version v2026.12.24.002
// @reason Show the host-style card and keep the raw path and note accessible.
// @version v2026.12.24.003
// @reason Match host rows: a single click selects and a double click opens one shell.
// @version v2026.12.24.004
// @reason Offer the same Connect action from the favorite menu and on double click.
// @version v2026.12.24.005
// @reason Align the branch with the host tile and indent a smaller star beside each shortcut.
func (a *App) folderFavoriteItems(c *ui.Context, m locales.Messages, tok theme.Tokens, h assets.Host, prefix string) {
	branchStart := hostTileStart + hostTileSize/2 - groupGuideInset
	for i, f := range h.FolderFavorites {
		key := "folder:" + prefix + h.ID + ":" + f.Path
		ui.Column(c.Key(key)).MarginStart(branchStart).PaddingStart(groupIndent).Shrink(0).
			DrawOver(func(p *ui.Painter, r ui.Rect) { groupGuide(p, r, tok, i == 0, i == len(h.FolderFavorites)-1) }).
			Children(func() {
				tip := f.Path
				if f.Note != "" {
					tip += "\n" + f.Note
				}
				row := ui.SidebarItem(c.Key("shortcut"), key, nil, a.pv(f.Name)).
					Reverse().Gap(theme.Space(1.5)).Description(a.pv(tip))
				if a.selected == key {
					row.Background(tok.Press).TextColor(tok.Text)
				}
				row.Children(func() {
					ui.Icon(c, icons.Star.SVG).Size(Small, Small).Shrink(0).TextColor(tok.Accent)
				})
				a.hostCardOn(c, m, tok, row, key, h, &f)
				connect := func() { a.openFolderFavorite(h.ID, f.Path, m) }
				if row.DoubleClicked() {
					connect()
				}
				a.contextMenu(row, func() []menuEntry {
					return []menuEntry{
						{Icon: icons.Run, Label: m.Connect(), Do: connect},
						menuSep,
						a.folderFavoriteEntry(h, f.Path, m),
						{Icon: icons.Star, Label: m.RemoveFavorite(), Do: func() {
							if err := a.store.SetFolderFavorite(h.ID, f, true); err != nil {
								a.toastError(m.FolderFavoriteSaveFailed())
							}
						}},
					}
				})
			})
	}
}

// openFolderFavorite rechecks the saved target and starts a separate terminal tab.
// @version v2026.12.24.001
// @version v2026.12.24.002
// @reason Name the new tab after the host and favorite before starting the session and saving its layout.
func (a *App) openFolderFavorite(host, dir string, m locales.Messages) {
	h, ok := a.store.Get(host)
	f, saved := h.FolderFavorite(dir)
	if !ok || !h.SSH() || !saved || !assets.ValidFolderPath(dir) {
		a.toastError(m.FolderFavoriteShellFailed())
		return
	}
	c, err := a.makeConnIn(host, layout.Terminal, 0, dir)
	if err != nil {
		a.toastError(m.ErrGeneric(securityErrorText(m, err)))
		return
	}
	a.ws.Open(c.item()).Title = h.Label() + " · " + f.Name
	a.shown(c)
}
