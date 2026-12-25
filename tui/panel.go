package tui

import (
	"context"
)

// Modal wraps arbitrary content with a title and independent lifetime.
// Width and Height set the content size. Zero sizes use the natural
// height and a default width of 64 cells.
type Modal struct {
	node
	Title     string
	Body      Element
	Style     ModalStyle
	Width     int
	Height    int
	Shortcuts []Shortcut
	OnKey     func(KeyEvent) bool
	OnMount   func(context.Context)
	OnUnmount func()
}

func (m *Modal) handlers() handlers {
	return handlers{
		shortcuts: m.Shortcuts,
		onKey:     m.OnKey,
	}
}

func (m *Modal) children() []Element {
	return []Element{m.Body}
}

func (m *Modal) SetStyle(s ModalStyle) {
	m.Style = s
	m.changed()
}

func (m *Modal) style() Style {
	t := m.theme()
	return merge(t.Default, t.Modal.Normal, m.Style.Normal)
}

func (m *Modal) measure(width int) (int, int) {
	w := m.Width
	h := m.Height
	if w <= 0 {
		w = 64
	}

	w = min(w, width)
	if h <= 0 {
		_, h = measure(m.Body, w)
		if m.Title != "" {
			h++
		}
	}

	return w, h
}

func (m *Modal) paint(c canvas) {
	if m.Title != "" && c.h > 1 {
		c.line(0, m.Title, merge(m.style(), m.theme().Modal.Title,
			m.Style.Title))
		c = c.sub(0, 1, c.w, c.h-1)
	}

	c.draw(m.Body)
}

// Panel groups content under a title and optional subtitle.
type Panel struct {
	node
	Title     string
	Subtitle  string
	Body      Element
	Style     PanelStyle
	Shortcuts []Shortcut
	OnKey     func(KeyEvent) bool
}

func (p *Panel) handlers() handlers {
	return handlers{
		shortcuts: p.Shortcuts,
		onKey:     p.OnKey,
	}
}

func (p *Panel) children() []Element {
	return []Element{p.Body}
}

func (p *Panel) SetStyle(s PanelStyle) {
	p.Style = s
	p.changed()
}

func (p *Panel) style() Style {
	t := p.theme()
	s := merge(t.Default, t.Panel.Normal, p.Style.Normal)
	if p.containsFocus() {
		s = merge(s, t.Panel.Focused, p.Style.Focused)
	}

	return s
}

func (p *Panel) measure(width int) (int, int) {
	w, h := measure(p.Body, width)
	for _, caption := range []string{p.Title, p.Subtitle} {
		if caption != "" {
			h++
			w = max(w, textWidth(caption))
		}
	}

	return w, h
}

func (p *Panel) paint(c canvas) {
	d := p.theme().Panel
	l := p.Style
	if p.Title != "" && c.h > 1 {
		c.line(0, p.Title, merge(p.style(), d.Title, l.Title))
		c = c.sub(0, 1, c.w, c.h-1)
	}

	if p.Subtitle != "" && c.h > 1 {
		c.line(0, p.Subtitle, merge(p.style(), d.Subtitle, l.Subtitle))
		c = c.sub(0, 1, c.w, c.h-1)
	}

	c.draw(p.Body)
}
