package tui

import (
	"fmt"
	"strings"
	"time"
)

// Label is a single line of plain text.
type Label struct {
	node
	Text  string
	Style Style
}

func (l *Label) SetText(value string) {
	l.Text = value
	l.changed()
}

func (l *Label) SetStyle(s Style) {
	l.Style = s
	l.changed()
}

func (l *Label) style() Style {
	t := l.theme()
	return merge(t.Default, t.Text, t.Label, l.Style)
}

func (l *Label) measure(int) (int, int) {
	return textWidth(l.Text), 1
}

func (l *Label) paint(c canvas) {
	s := l.style()
	c.line(aligned(c.h-1, s.Vertical), l.Text, s)
}

// Text is a static block of plain text, one row for each line. With
// Wrap a line that is wider than the block goes on in the next row,
// between words where it has spaces. The block is as tall as its rows
// and takes no focus, use TextView for text that scrolls. An empty
// Text is hidden and releases its space. Color sets the foreground.
type Text struct {
	node
	Text  string
	Wrap  bool
	Color Color
	Style Style
	view  textWindow
	shown string
}

func (t *Text) SetText(value string) {
	if t.Text != value {
		t.Text = value
		t.changed()
	}
}

func (t *Text) SetColor(color Color) {
	t.Color = color
	t.changed()
}

func (t *Text) SetStyle(s Style) {
	t.Style = s
	t.changed()
}

func (t *Text) handlers() handlers {
	return handlers{
		hidden: t.Text == "",
	}
}

func (t *Text) style() Style {
	theme := t.theme()
	return merge(theme.Default, theme.Text, t.Style, Style{
		Foreground: t.Color,
	})
}

func (t *Text) window(width int) *textWindow {
	if t.shown != t.Text || t.view.lines == nil {
		lines := strings.Split(t.Text, "\n")
		for i, line := range lines {
			lines[i] = plainLine(line)
		}

		t.view = textWindow{
			lines: lines,
			words: true,
		}
		t.shown = t.Text
	}

	t.view.resize(width, 1, t.Wrap)

	return &t.view
}

func (t *Text) measure(width int) (w, h int) {
	v := t.window(width)
	for i, line := range v.lines {
		h += len(v.starts(i))
		w = max(w, textWidth(line))
	}

	return min(w, width), h
}

func (t *Text) paint(c canvas) {
	s := t.style()
	v := t.window(c.w)
	y := 0
	for i := range v.lines {
		line := v.line(i)
		starts := v.starts(i)
		for j, start := range starts {
			end := len(line)
			if j+1 < len(starts) {
				end = starts[j+1]
			}

			if y >= c.h {
				return
			}

			part := line[start:end]
			c.text(aligned(c.w-textWidth(part), s.Align), y, part, s)
			y++
		}
	}
}

// Badge uses Color as a foreground override, retaining a text cue.
type Badge struct {
	node
	Text  string
	Color Color
	Style Style
}

func (b *Badge) SetText(value string) {
	b.Text = value
	b.changed()
}

func (b *Badge) SetStyle(s Style) {
	b.Style = s
	b.changed()
}

func (b *Badge) style() Style {
	t := b.theme()
	return merge(t.Default, t.Badge, b.Style, Style{
		Foreground: b.Color,
	})
}

func (b *Badge) measure(int) (int, int) {
	return textWidth(b.Text), 1
}

func (b *Badge) paint(c canvas) {
	s := b.style()
	c.line(aligned(c.h-1, s.Vertical), b.Text, s)
}

// Alert displays a persistent message. SetText("") hides it and
// releases its layout space. Color defaults to the error role.
type Alert struct {
	node
	Text  string
	Color Color
	Style Style
}

func (a *Alert) SetText(text string) {
	a.Text = text
	a.changed()
}

func (a *Alert) SetStyle(style Style) {
	a.Style = style
	a.changed()
}

func (a *Alert) handlers() handlers {
	return handlers{
		hidden: a.Text == "",
	}
}

func (a *Alert) measure(width int) (int, int) {
	return width, 1
}

func (a *Alert) style() Style {
	t := a.theme()
	return merge(
		t.Default,
		t.Label,
		Style{
			Foreground: ColorError,
			Bold:       On,
		},
		a.Style,
		Style{
			Foreground: a.Color,
		},
	)
}

func (a *Alert) paint(c canvas) {
	c.line(0, "! "+a.Text, a.style())
}

// Separator draws a horizontal divider with an optional section title.
type Separator struct {
	node
	Title string
	Style Style
}

func (d *Separator) SetStyle(s Style) {
	d.Style = s
	d.changed()
}

func (d *Separator) style() Style {
	t := d.theme()
	return merge(t.Default, t.Separator, d.Style)
}

func (d *Separator) measure(width int) (int, int) {
	return width, 1
}

func (d *Separator) paint(c canvas) {
	c.text(0, 0, strings.Repeat("─", c.w), d.style())
	if d.Title != "" {
		c.text(0, 0, d.Title+" ", d.style())
	}
}

// StatusBar displays a key/value summary.
type StatusBar struct {
	node
	Label string
	Text  string
	Style StatusBarStyle
}

func (b *StatusBar) SetStyle(s StatusBarStyle) {
	b.Style = s
	b.changed()
}

func (b *StatusBar) SetText(value string) {
	b.Text = value
	b.changed()
}

func (b *StatusBar) style() Style {
	t := b.theme()
	return merge(t.Default, t.StatusBar.Normal, b.Style.Normal)
}

func (b *StatusBar) measure(int) (int, int) {
	return textWidth(b.Label) + textWidth(b.Text) + 1, 1
}

func (b *StatusBar) paint(c canvas) {
	d := b.theme().StatusBar
	l := b.Style
	x := 0
	if b.Label != "" {
		c.text(0, 0, b.Label, merge(b.style(), d.Label, l.Label))
		x = textWidth(b.Label) + 1
	}

	c.text(x, 0, b.Text, merge(b.style(), d.Value, l.Value))
}

// ProgressBar displays a known percentage, clamped to 0..100.
type ProgressBar struct {
	node
	Initial int
	Style   ProgressBarStyle
	value   int
	ready   bool
}

func (p *ProgressBar) init() {
	if !p.ready {
		p.SetValue(p.Initial)
	}
}

func (p *ProgressBar) SetValue(n int) {
	p.ready = true
	p.value = clamp(n, 0, 100)
	p.changed()
}

func (p *ProgressBar) Value() int {
	p.init()
	return p.value
}

func (p *ProgressBar) SetStyle(s ProgressBarStyle) {
	p.Style = s
	p.changed()
}

func (p *ProgressBar) style() Style {
	t := p.theme()
	return merge(t.Default, t.ProgressBar.Normal, p.Style.Normal)
}

func (p *ProgressBar) measure(width int) (int, int) {
	return min(24, width), 1
}

func (p *ProgressBar) paint(c canvas) {
	d := p.theme().ProgressBar
	l := p.Style
	n := max(0, c.w-5)
	full := n * p.Value() / 100
	c.text(0, 0, strings.Repeat("#", full),
		merge(p.style(), d.Filled, l.Filled))
	c.text(full, 0, strings.Repeat("-", n-full),
		merge(p.style(), d.Remaining, l.Remaining))
	c.text(n, 0, fmt.Sprintf(" %3d%%", p.value),
		merge(p.style(), d.Label, l.Label))
}

// Spinner indicates work with an unknown duration.
type Spinner struct {
	node
	Label string
	Style SpinnerStyle
}

func (p *Spinner) SetStyle(s SpinnerStyle) {
	p.Style = s
	p.changed()
}

func (p *Spinner) SetText(value string) {
	p.Label = value
	p.changed()
}

func (p *Spinner) style() Style {
	t := p.theme()
	return merge(t.Default, t.Spinner.Normal, p.Style.Normal)
}

func (p *Spinner) measure(width int) (int, int) {
	return textWidth(p.Label) + 2, 1
}

func (p *Spinner) paint(c canvas) {
	mark := "*"
	if p.app != nil && !p.app.opts.DisableAnimations {
		const interval = 150 * time.Millisecond
		now := time.Now()
		mark = string("|/-\\"[(now.UnixNano()/int64(interval))%4])
		p.app.animateAt = now.Truncate(interval).Add(interval)
	}

	c.text(0, 0, mark, merge(p.style(), p.theme().Spinner.Indicator,
		p.Style.Indicator))
	c.text(2, 0, p.Label, p.style())
}
