package tui

import (
	"context"
	"errors"
	"fmt"
)

// Page describes one screen. OnMount may launch workers. Its context
// remains live under a covering page and is canceled before OnUnmount.
type Page struct {
	Title     string
	Body      Element
	Shortcuts []Shortcut
	OnKey     func(KeyEvent) bool
	OnMount   func(context.Context)
	OnUnmount func()
	OnResize  func(width, height int)
}

// layer owns the mounted tree, including its remembered focus.
type layer struct {
	page      *Page
	root      Element
	focus     Element
	nodes     []Element
	ctx       context.Context
	cancel    context.CancelFunc
	mounted   bool
	onUnmount func()
	// box is where a dialog was drawn last.
	box rect
}

func (a *App) active() *layer {
	if n := len(a.modals); n > 0 {
		return a.modals[n-1]
	}

	if n := len(a.pages); n > 0 {
		return a.pages[n-1]
	}

	return nil
}

func (a *App) topModal() Element {
	if len(a.modals) == 0 {
		return nil
	}
	return a.active().root
}

func (a *App) invalidateRoute() {
	a.revision++
	a.clearSequence()
	a.dirty = true
}

func (a *App) changeFocus(next Element) {
	if a.focus == next {
		return
	}

	a.invalidateRoute()
	rev := a.revision
	if old := a.focus; old != nil {
		a.focus = nil
		old.base().focused = false

		if blur := old.handlers().blur; blur != nil {
			blur()
		}
	}

	if next == nil || rev != a.revision {
		return
	}

	a.focus = next
	a.active().focus = next
	next.base().focused = true

	if focus := next.handlers().focus; focus != nil {
		focus()
	}
}

// Focus moves to an available element of the active page or top dialog.
func (a *App) Focus(e Element) {
	if l := a.active(); l != nil {
		for _, v := range l.available() {
			if v == e {
				a.changeFocus(e)
				return
			}
		}
	}
}

// Focused returns the active control, or nil for a screen without one.
func (a *App) Focused() Element {
	return a.focus
}

func (a *App) moveFocus(delta int) {
	l := a.active()
	if l == nil {
		return
	}

	if delta == 0 && a.focus != nil && a.focus == l.focus {
		// Most events leave the current path enabled and visible.
		// Avoid visiting unrelated controls for every keystroke.
		available := true
		for e := a.focus; e != nil; e = e.base().parent {
			h := e.handlers()
			if h.disabled || h.hidden || (e == a.focus && !h.focusable) {
				available = false
				break
			}
		}

		if available {
			return
		}
	}

	available := l.available()
	if len(available) == 0 {
		a.changeFocus(nil)
		return
	}

	index := 0
	for i, e := range available {
		if e == l.focus {
			index = (i + delta + len(available)) % len(available)
			break
		}
	}

	a.changeFocus(available[index])
}

func (a *App) mount(page *Page, root Element, replace bool) {
	if a.stopped {
		return
	}

	l := &layer{
		page: page,
		root: root,
	}
	var mount func(context.Context)
	if page != nil {
		err := validateShortcuts(page.Shortcuts)
		if err != nil {
			a.err = fmt.Errorf("tui: page %q: %w", clean(page.Title), err)
			return
		}

		mount = page.OnMount
		l.onUnmount = page.OnUnmount
	} else if m, ok := root.(*Modal); ok {
		mount = m.OnMount
		l.onUnmount = m.OnUnmount
	}

	l.ctx, l.cancel = context.WithCancel(a.ctx)
	err := l.attach(a, root, nil)
	if err != nil {
		l.detach()
		a.err = err
		return
	}

	a.changeFocus(nil)
	a.invalidateRoute()
	if page != nil {
		if replace && len(a.pages) > 0 {
			old := a.active()
			a.pages[len(a.pages)-1] = l
			old.detach()
		} else {
			a.pages = append(a.pages, l)
		}
	} else {
		a.modals = append(a.modals, l)
	}

	l.mounted = true
	if mount != nil {
		mount(l.ctx)
	}

	if l == a.active() && a.focus == nil {
		a.moveFocus(0)
	}
}

// Push covers the current page. Navigation below an open modal is suspended.
func (a *App) Push(page *Page) {
	if len(a.modals) != 0 {
		return
	}

	if page == nil {
		a.err = errors.New("tui: missing page")
		return
	}

	a.mount(page, page.Body, false)
}

// OpenModal confines focus, shortcuts and default navigation to root.
func (a *App) OpenModal(root Element) {
	if root != nil {
		a.mount(nil, root, false)
	}
}

func (a *App) guard(layers []*layer, proceed func()) {
	for _, l := range layers {
		for _, e := range l.nodes {
			if f, ok := e.(*Form); ok && f.Dirty() {
				name := f.Title
				if name == "" {
					name = "this form"
				}

				a.Confirm("Unsaved changes",
					"Discard changes to "+name+"?", proceed)
				return
			}
		}
	}

	proceed()
}

// Replace removes the current page and mounts its replacement.
func (a *App) Replace(page *Page) {
	if a.topModal() != nil || page == nil {
		return
	}

	if len(a.pages) == 0 {
		a.Push(page)
		return
	}

	a.guard([]*layer{a.active()}, func() {
		a.mount(page, page.Body, true)
	})
}

// Pop returns to the preceding page. The root page stays mounted.
func (a *App) Pop() {
	if a.topModal() != nil || len(a.pages) < 2 {
		return
	}

	a.guard([]*layer{a.active()}, func() {
		a.changeFocus(nil)
		a.invalidateRoute()
		old := a.active()
		a.pages[len(a.pages)-1] = nil
		a.pages = a.pages[:len(a.pages)-1]
		old.detach()
		a.moveFocus(0)
	})
}

// CloseModal closes the top dialog after checking for unsaved changes.
func (a *App) CloseModal() {
	if a.topModal() != nil {
		a.guard([]*layer{a.active()}, a.removeModal)
	}
}

func (a *App) removeModal() {
	a.dismiss(a.topModal())
}

// Dismiss closes the dialog with this root and every dialog above it,
// without asking about unsaved changes. Use it for a dialog that the
// application closes itself, a progress notice for example. A root
// that is not open is ignored.
func (a *App) Dismiss(root Element) {
	if root != nil {
		a.dismiss(root)
	}
}

// Completing a save can also invalidate a nested discard confirmation.
func (a *App) dismiss(root Element) {
	for i, l := range a.modals {
		if root != l.root {
			continue
		}

		a.changeFocus(nil)
		a.invalidateRoute()
		for len(a.modals) > i {
			top := a.active()
			a.modals[len(a.modals)-1] = nil
			a.modals = a.modals[:len(a.modals)-1]
			top.detach()
		}

		a.moveFocus(0)
		return
	}
}

// Quit requests a normal exit, confirming the loss of unsaved drafts.
func (a *App) Quit() {
	all := append([]*layer(nil), a.pages...)
	a.guard(append(all, a.modals...), func() {
		a.stopped = true
		a.invalidateRoute()
	})
}

func (a *App) shutdown() {
	a.stopped = true
	close(a.done)
	a.invalidateRoute()
	a.changeFocus(nil)
	for _, stack := range [][]*layer{a.modals, a.pages} {
		for i := len(stack) - 1; i >= 0; i-- {
			stack[i].detach()
		}
	}

	a.modals = nil
	a.pages = nil
}
