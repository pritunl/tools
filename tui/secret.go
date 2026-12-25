package tui

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

const (
	secretLimit = 4096
	// redactMin is the shortest value that is taken out of a message.
	redactMin = 4
)

// Secret is a masked field for a passphrase, a token or a key. Its text
// lives in one buffer that never grows, an edit leaves no older copy
// behind. The buffer is cleared by Clear, after a successful save and
// when the field is detached. Text is added and removed at its end.
//
// Bytes returns a copy for the caller to clear after use. Value and
// SetValue are for a secret that ends up in a Go string anyway, which
// cannot be erased. Keep an existing credential outside the UI and
// start with an empty field.
type Secret struct {
	fieldState
	Label       string
	Hint        string
	Placeholder string
	Required    bool
	ReadOnly    bool
	Disabled    bool
	Visible     func() bool
	// MaxBytes bounds the value, 4096 when zero. It is read once, when
	// the first byte arrives.
	MaxBytes int
	// Validate sees the live buffer and must not keep it.
	Validate  func([]byte) error
	Style     InputStyle
	Shortcuts []Shortcut
	OnChange  func()
	OnKey     func(KeyEvent) bool
	OnFocus   func()
	OnBlur    func()

	buf []byte
}

// Format keeps the value out of formatted output of the field itself.
func (s Secret) Format(w fmt.State, verb rune) {
	w.Write([]byte("*****"))
}

func (s *Secret) add(text []byte) bool {
	if len(text) == 0 {
		return true
	}

	if s.buf == nil {
		limit := s.MaxBytes
		if limit <= 0 {
			limit = secretLimit
		}

		s.buf = make([]byte, 0, limit)
	}

	if len(text) > cap(s.buf)-len(s.buf) {
		s.fieldState.SetError(fmt.Sprintf("At most %d bytes", cap(s.buf)))
		return false
	}

	s.buf = append(s.buf, text...)
	s.edited()

	return true
}

func (s *Secret) edited() {
	s.message = ""
	s.changed()
	if s.OnChange != nil {
		s.OnChange()
	}
}

func (s *Secret) wipe() {
	clear(s.buf[:cap(s.buf)])
	s.buf = s.buf[:0]
}

// Len returns the size of the value in bytes.
func (s *Secret) Len() int {
	return len(s.buf)
}

// Bytes returns a copy of the value. Clear it after use.
func (s *Secret) Bytes() []byte {
	return append([]byte(nil), s.buf...)
}

// Equal compares the value with the one of another field, a repeated
// passphrase for example, without copying either.
func (s *Secret) Equal(other *Secret) bool {
	return other != nil && bytes.Equal(s.buf, other.buf)
}

// Value returns the value as a string, which stays in memory until the
// runtime reuses it.
func (s *Secret) Value() string {
	return string(s.buf)
}

// SetValue replaces the value. The string it is given cannot be erased.
func (s *Secret) SetValue(value string) {
	if string(s.buf) == value {
		return
	}

	s.wipe()
	if value == "" {
		s.edited()
		return
	}

	s.add([]byte(value))
}

// Clear erases the value.
func (s *Secret) Clear() {
	if len(s.buf) != 0 {
		s.wipe()
		s.edited()
	}
}

func (s *Secret) IsVisible() bool {
	return s.isVisible(s.Visible)
}

func (s *Secret) SetStyle(style InputStyle) {
	s.Style = style
	s.changed()
}

func (s *Secret) dirty() bool {
	return len(s.buf) != 0
}

// A secret that was saved has no reason to stay in the field.
func (s *Secret) commit() {
	s.wipe()
}

func (s *Secret) unmount() {
	s.wipe()
	s.message = ""
}

// redact keeps the value out of a message that repeats it. A value of
// a few bytes is left alone: it occurs in any text, and the marks
// would show where its characters are.
func (s *Secret) redact(text string) string {
	if len(s.buf) < redactMin || !bytes.Contains([]byte(text), s.buf) {
		return text
	}
	return string(bytes.ReplaceAll([]byte(text), s.buf, []byte("*****")))
}

// SetError keeps a copy of the current secret out of inline diagnostics.
func (s *Secret) SetError(text string) {
	s.fieldState.SetError(s.redact(text))
}

func (s *Secret) check() error {
	if s.Required && len(s.buf) == 0 {
		return errRequired
	}

	if s.Validate != nil {
		return s.Validate(s.buf)
	}

	return nil
}

func (s *Secret) view() fieldView {
	return fieldView{&s.fieldState, s.Label, s.Hint, s.Required,
		s.ReadOnly, s.Disabled, &s.theme().Secret, &s.Style}
}

func (s *Secret) style() Style {
	return s.view().style()
}

func (s *Secret) caption() string {
	return s.view().caption()
}

func (s *Secret) measure(width int) (int, int) {
	return s.view().measure(width)
}

// Only masks are painted, one for each character. A value that is wider
// than the field shows its end, where text is added.
func (s *Secret) paint(c canvas) {
	v := s.view()
	c, style := v.draw(c)
	if c.w <= 0 {
		return
	}

	d := v.defaults
	l := v.local
	cursor := merge(style, d.Cursor, l.Cursor)
	count := utf8.RuneCount(s.buf)
	if count == 0 {
		p := merge(style, d.Placeholder, l.Placeholder)
		x := aligned(c.w-max(1, textWidth(s.Placeholder)), p.Align)
		c.text(x, 0, s.Placeholder, p)
		if s.focused {
			r, _ := utf8.DecodeRuneInString(s.Placeholder)
			if s.Placeholder == "" {
				r = ' '
			}

			c.text(x, 0, string(r), merge(p, d.Cursor, l.Cursor))
		}

		return
	}

	room := c.w
	if s.focused {
		room--
	}

	count = clamp(count, 0, room)
	x := 0
	if style.Align == AlignRight || style.Align == AlignCenter {
		x = aligned(room-count, style.Align)
	}

	c.text(x, 0, strings.Repeat("*", count), style)
	if s.focused {
		c.text(x+count, 0, " ", cursor)
	}
}

func (s *Secret) handlers() handlers {
	return handlers{
		shortcuts:  s.Shortcuts,
		onKey:      s.OnKey,
		focus:      s.OnFocus,
		blur:       s.OnBlur,
		focusable:  true,
		disabled:   s.Disabled,
		hidden:     !visible(s.Visible),
		text:       !s.ReadOnly,
		key:        s.key,
		paste:      s.paste,
		navigation: secretNavigation,
	}
}

func (s *Secret) key(e KeyEvent) bool {
	if s.ReadOnly {
		return false
	}

	switch e.Key {
	case KeyBackspace, KeyDelete:
		if n := len(s.buf); n != 0 {
			_, size := utf8.DecodeLastRune(s.buf)
			clear(s.buf[n-size:])
			s.buf = s.buf[:n-size]
			s.edited()
		}
	case Ctrl('u'):
		s.Clear()
	default:
		if !e.Key.printable() {
			return false
		}

		var enc [utf8.UTFMax]byte
		n := utf8.EncodeRune(enc[:], e.Key.Rune())
		s.add(enc[:n])
		clear(enc[:])
	}

	return true
}

var errSecretPaste = errors.New("Paste has characters a secret cannot hold")

// A paste is taken as a whole or not at all. The line ending that a
// copied line brings along is no part of the secret.
func (s *Secret) paste(raw []byte) bool {
	if s.ReadOnly {
		return true
	}

	raw = bytes.TrimSuffix(bytes.TrimSuffix(raw, []byte("\n")), []byte("\r"))
	if !utf8.Valid(raw) {
		s.fieldState.SetError(errSecretPaste.Error())
		return true
	}

	for _, b := range raw {
		if b < 0x20 || b == 0x7f {
			s.fieldState.SetError(errSecretPaste.Error())
			return true
		}
	}

	s.add(raw)

	return true
}

func secretNavigation() []Shortcut {
	return []Shortcut{
		{Key: KeyBackspace, Aliases: []Key{KeyDelete}, Label: "Delete text"},
		{Key: Ctrl('u'), Label: "Clear"},
	}
}
