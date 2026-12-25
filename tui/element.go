package tui

import (
	"context"
	"fmt"
)

// Element is a retained control or container. Pass pointers, and mount
// each instance only once in a tree. Use setters on the UI goroutine.
type Element interface {
	base() *node
	measure(width int) (int, int)
	paint(canvas)
	handlers() handlers
}

type handlers struct {
	shortcuts  []Shortcut
	builtins   []Shortcut
	navigation func() []Shortcut
	busy       bool
	onKey      func(KeyEvent) bool
	key        func(KeyEvent) bool
	focus      func()
	blur       func()
	paste      func([]byte) bool
	focusable  bool
	hidden     bool
	disabled   bool
	text       bool
}

type node struct {
	app         *App
	parent      Element
	ctx         context.Context
	initialized bool
	focused     bool
	bounds      rect
	clip        rect
}

func (n *node) base() *node {
	return n
}

func (n *node) handlers() handlers {
	return handlers{}
}

func (n *node) theme() *Theme {
	if n.app == nil {
		return &ThemeDefault
	}
	return &n.app.theme
}

func (n *node) changed() {
	if n.app != nil {
		n.app.dirty = true
	}
}

func (n *node) containsFocus() bool {
	if n.app != nil {
		for e := n.app.focus; e != nil; e = e.base().parent {
			if e.base() == n {
				return true
			}
		}
	}

	return false
}

func childrenOf(e Element) []Element {
	if c, ok := e.(interface{ children() []Element }); ok {
		return c.children()
	}
	return nil
}

// walk visits even hidden children so a form can retain drafts and
// release resources independently of which elements are being painted.
func walk(e Element, visit func(Element)) {
	if e == nil {
		return
	}

	visit(e)
	for _, child := range childrenOf(e) {
		walk(child, visit)
	}
}

func (l *layer) attach(a *App, e, parent Element) error {
	if e == nil {
		return nil
	}

	n := e.base()
	if n.app != nil {
		return fmt.Errorf("tui: %T already mounted", e)
	}

	n.app = a
	n.parent = parent
	n.ctx = l.ctx
	l.nodes = append(l.nodes, e)

	if !n.initialized {
		n.initialized = true
		if i, ok := e.(interface{ init() }); ok {
			i.init()
		}
	}

	err := validateShortcuts(e.handlers().shortcuts)
	if err != nil {
		return fmt.Errorf("tui: %T: %w", e, err)
	}

	for _, child := range childrenOf(e) {
		err := l.attach(a, child, e)
		if err != nil {
			return err
		}
	}

	return nil
}

func (l *layer) detach() {
	l.cancel()
	for i := len(l.nodes) - 1; i >= 0; i-- {
		e := l.nodes[i]
		if u, ok := e.(interface{ unmount() }); ok {
			u.unmount()
		}

		n := e.base()
		n.ctx = nil
		n.app = nil
		n.parent = nil
		n.focused = false
	}

	if l.mounted && l.onUnmount != nil {
		l.onUnmount()
	}
}

func (l *layer) available() []Element {
	return focusableElements(l.root)
}

func focusableElements(root Element) []Element {
	var all []Element
	var add func(Element)
	add = func(e Element) {
		if e == nil {
			return
		}

		h := e.handlers()
		if h.disabled || h.hidden {
			return
		}

		if h.focusable {
			all = append(all, e)
		}

		start := len(all)
		for _, child := range childrenOf(e) {
			add(child)
		}

		// A read-only scroll region has no descendant to receive its keys.
		layout, ok := e.(*Layout)
		if ok && layout.kind == scroll && len(all) == start {
			_, h := measure(layout.items[0], layout.bounds.w)
			if h > layout.bounds.h {
				all = append(all, e)
			}
		}
	}

	add(root)

	return all
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func clamp(x, low, high int) int {
	return max(low, min(x, high))
}
