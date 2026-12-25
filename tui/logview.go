package tui

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

// LogView follows new lines by default. Up, Page Up, Home and successful
// searches pause follow. End resumes. Set limits before the first Append.
// Nonpositive limits mean 2000 lines with at most 4096 bytes each.
type LogView struct {
	node
	MaxLines     int
	MaxLineBytes int
	Wrap         bool
	Disabled     bool
	Style        LogViewStyle

	Shortcuts []Shortcut
	OnKey     func(KeyEvent) bool
	OnFocus   func()
	OnBlur    func()

	view      textWindow
	paused    bool
	unread    int
	dropped   int
	truncated int
}

// Append adds one line or a newline-delimited batch, on the UI goroutine.
// A single trailing newline terminates the last line in the batch.
func (v *LogView) Append(text string) {
	limit := v.MaxLines
	size := v.MaxLineBytes
	if limit <= 0 {
		limit = 2000
	}

	if size <= 0 {
		size = 4096
	}

	for {
		raw, tail, _ := strings.Cut(text, "\n")
		line, truncated := logLine(raw, size)
		if truncated {
			v.truncated++
		}

		v.push(line, limit)
		if tail == "" {
			break
		}

		text = tail
	}

	v.changed()
}

// Bound the input before expanding tabs, then bound the final UTF-8 text.
// Clone short lines to release the rest of a potentially much larger batch.
func logLine(raw string, limit int) (string, bool) {
	raw = strings.TrimSuffix(raw, "\r")
	tooLong := len(raw) > limit
	line := plainLine(raw[:min(len(raw), limit)])
	if !tooLong && len(line) <= limit {
		return strings.Clone(line), false
	}

	marker := "..."[:min(3, limit)]
	end := min(len(line), limit-len(marker))
	for end > 0 && end < len(line) && !utf8.RuneStart(line[end]) {
		end--
	}

	return line[:end] + marker, true
}

func (v *LogView) push(line string, limit int) {
	w := &v.view
	if v.paused {
		v.unread++
	}

	if len(w.lines) < limit {
		w.lines = append(w.lines, line)
		return
	}

	// Overwrite the oldest line in place. Anchor the viewport and match
	// to their existing contents for as long as those contents survive.
	v.dropped++
	w.lines[w.head] = line
	w.head = (w.head + 1) % limit
	w.offsets = w.offsets[:0]

	if w.top.line == 0 {
		w.top.part = 0
	} else {
		w.top.line--
	}

	if w.found {
		w.matchLine--
		w.found = w.matchLine >= 0
	}
}

// Clear discards scrollback, counters and search state and resumes follow.
func (v *LogView) Clear() {
	v.view = textWindow{}
	v.paused = false
	v.unread = 0
	v.dropped = 0
	v.truncated = 0
	v.changed()
}

// Follow jumps to the tail and keeps the newest output in view.
func (v *LogView) Follow() {
	v.paused = false
	v.view.top = v.view.bottom()
	v.unread = 0
	v.changed()
}

// Following reports whether new output automatically scrolls the view.
func (v *LogView) Following() bool {
	return !v.paused
}

// Unread counts lines received since follow paused.
func (v *LogView) Unread() int {
	return v.unread
}

// Dropped counts lines evicted from scrollback.
func (v *LogView) Dropped() int {
	return v.dropped
}

// Truncated counts lines shortened to fit MaxLineBytes.
func (v *LogView) Truncated() int {
	return v.truncated
}

// SetWrap chooses between wrapped lines and horizontal scrolling.
func (v *LogView) SetWrap(wrap bool) {
	v.Wrap = wrap
	v.changed()
}

// SetStyle replaces local style overrides.
func (v *LogView) SetStyle(style LogViewStyle) {
	v.Style = style
	v.changed()
}

// Find pauses follow at the first literal match in the retained lines.
// An empty query clears the search.
func (v *LogView) Find(query string) bool {
	return v.seek(v.view.find(query))
}

// FindNext pauses follow at the next match.
func (v *LogView) FindNext() bool {
	return v.seek(v.view.search(false))
}

// FindPrevious pauses follow at the previous match.
func (v *LogView) FindPrevious() bool {
	return v.seek(v.view.search(true))
}

func (v *LogView) seek(matched bool) bool {
	if matched {
		v.paused = true
	}

	v.changed()

	return matched
}

func (v *LogView) handlers() handlers {
	keys := append(v.view.shortcuts(), Shortcut{
		Key:   KeyEnd,
		Label: "Follow",
	})
	if !v.paused {
		keys = append(keys, Shortcut{
			Key:   KeyUp,
			Label: "Pause",
		})
	}

	return handlers{
		shortcuts: v.Shortcuts,
		onKey:     v.OnKey,
		disabled:  v.Disabled,
		focus:     v.OnFocus,
		blur:      v.OnBlur,
		focusable: true,
		navigation: func() []Shortcut {
			return viewNavigation(v.Wrap)
		},
		key:      v.key,
		builtins: keys,
	}
}

func (v *LogView) key(e KeyEvent) bool {
	switch e.Key {
	case KeyEnd:
		v.Follow()
		return true
	case KeyUp, KeyPageUp, KeyHome:
		if !v.paused {
			v.view.top = v.view.bottom()
			v.paused = true
		}
	}

	handled := v.view.key(&v.node, e.Key, v.Find)
	if handled && v.view.found && (e.Key == Char('n') || e.Key == Char('N')) {
		v.paused = true
	}

	return handled
}

func (v *LogView) appearance() viewAppearance {
	return viewStyle(&v.node, v.Disabled, &v.theme().LogView, &v.Style)
}

func (v *LogView) style() Style {
	return v.appearance().normal
}

func (v *LogView) measure(width int) (int, int) {
	return width, 8
}

func (v *LogView) status() string {
	s := "Following"
	if v.paused {
		s = "Paused  " + strconv.Itoa(v.unread) + " new  End to follow"
	}
	if v.dropped > 0 {
		s += "  " + strconv.Itoa(v.dropped) + " dropped"
	}
	if v.truncated > 0 {
		s += "  " + strconv.Itoa(v.truncated) + " truncated"
	}

	return s
}

func (v *LogView) paint(c canvas) {
	v.view.paint(c, v.appearance(), v.Wrap, v.status(), !v.paused)
}
