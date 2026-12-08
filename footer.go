package main

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// footerView is the bar with the open files and the help, settings, generator and lock buttons.
type footerView struct {
	a    *App
	root *fyne.Container
	bg   *canvas.Rectangle
	row  *fyne.Container
}

func newFooterView(a *App) *footerView {
	f := &footerView{a: a, bg: canvas.NewRectangle(theme.Color(theme.ColorNameHeaderBackground))}
	f.row = container.New(&rowLayout{Gap: 0, Stretch: 0})
	f.root = container.NewStack(f.bg, container.New(layout.NewCustomPaddedVBoxLayout(0), widget.NewSeparator(), f.row))
	return f
}

// genButton is the lightning bolt that opens the generator over itself.
func (f *footerView) genButton() *iconButton {
	var b *iconButton
	b = f.button(iconBolt, func() { f.a.showGenerator(b) })
	return b
}

func (f *footerView) button(res fyne.Resource, tap func()) *iconButton {
	b := newIconButton(res, tap)
	b.W, b.H = 50, footerHeight
	return b
}

func (f *footerView) refresh() {
	a := f.a
	f.bg.FillColor = theme.Color(theme.ColorNameHeaderBackground)
	f.bg.Refresh()

	open := newTapRow(container.New(&rowLayout{Gap: 6, Stretch: 1}, widget.NewIcon(theme.ContentAddIcon()), openLabel(a)), func() {
		if a.hasVaults() && a.openScreen.root.Visible() {
			a.updateScreens()
			return
		}
		a.openFromAnywhere()
	})
	open.MinHeight = footerHeight
	open.Pad = fyne.NewSize(12, 0)

	// The stretch child must be the first one, because rowLayout takes its index.
	objs := []fyne.CanvasObject{open}
	for _, v := range a.vaults {
		v := v
		name := v.Name
		icon := iconUnlock
		nameLabel := newCLabel(name, theme.ColorNameForeground)
		nameLabel.Natural = true
		items := []fyne.CanvasObject{widget.NewIcon(icon), nameLabel}
		if v.syncing {
			items = append(items, widget.NewIcon(iconSpinner))
		} else if v.Modified {
			items = append(items, widget.NewIcon(iconDot))
		}
		r := newTapRow(container.NewHBox(items...), nil)
		r.OnTap = func() { f.fileMenu(v, r) }
		r.MinHeight = footerHeight
		r.Pad = fyne.NewSize(12, 0)
		objs = append(objs, r)
	}
	objs = append(objs,
		f.button(theme.HelpIcon(), func() { a.openSettings("Help") }),
		f.button(theme.SettingsIcon(), func() { a.toggleSettings() }),
		f.genButton(),
		f.button(theme.LogoutIcon(), func() { a.lock() }),
	)
	// KeeWeb lists the files first, then the stretching Open / New area. Put the open row after the files.
	if len(a.vaults) > 0 {
		ordered := append([]fyne.CanvasObject{}, objs[1:1+len(a.vaults)]...)
		ordered = append(ordered, objs[0])
		ordered = append(ordered, objs[1+len(a.vaults):]...)
		objs = ordered
		f.row.Layout = &rowLayout{Gap: 0, Stretch: len(a.vaults)}
	} else {
		f.row.Layout = &rowLayout{Gap: 0, Stretch: 0}
	}
	f.row.Objects = objs
	f.row.Refresh()
	f.root.Refresh()
}

// A file in the footer opens its settings page, which has Sync, Save and Close like KeeWeb.
func (f *footerView) fileMenu(v *Vault, anchor fyne.CanvasObject) {
	f.a.openSettings("file:" + v.Name)
}

func (a *App) confirmClose(v *Vault) {
	if !v.Modified || v.Demo {
		a.closeVault(v)
		return
	}
	d := newConfirm("Close without saving?", "Your changes will be lost.", "Close", func() { a.closeVault(v) }, a)
	d.Show()
}

func openLabel(a *App) fyne.CanvasObject {
	l := newCLabel("Open / New", theme.ColorNamePlaceHolder)
	l.HideCut = true
	l.Suppress = a.isMobile // KeeWeb shows only the plus on a phone
	return l
}
