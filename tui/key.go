package tui

import (
	"strconv"
	"unicode"
	"unicode/utf8"
)

// Modifier is the set of modifiers reported by the terminal.
type Modifier uint8

const (
	ModShift Modifier = 1 << iota
	ModAlt
	ModCtrl
)

// Key is a comparable key including its modifiers. Its zero value is unset.
// Use the named keys or Char, Ctrl and Alt to construct shortcuts.
type Key uint32

// Keep special keys outside the Unicode range, below the modifier bits.
const (
	modOffset       = 24
	keyMask     Key = 1<<modOffset - 1
	KeySpace    Key = ' '
	KeyShiftTab     = KeyTab | Key(ModShift)<<modOffset
)

const (
	KeyEnter Key = utf8.MaxRune + 1 + iota
	KeyEsc
	KeyTab
	KeyBackspace
	KeyDelete
	KeyInsert
	KeyUp
	KeyDown
	KeyLeft
	KeyRight
	KeyHome
	KeyEnd
	KeyPageUp
	KeyPageDown
	KeyF1
	KeyF2
	KeyF3
	KeyF4
	KeyF5
	KeyF6
	KeyF7
	KeyF8
	KeyF9
	KeyF10
	KeyF11
	KeyF12
)

// KeyEvent identifies a normalized key and its character, if present.
type KeyEvent struct {
	Key  Key
	Rune rune
	Mod  Modifier
}

// Char returns the key for a printable character, preserving case.
func Char(ch rune) Key {
	if !utf8.ValidRune(ch) || unicode.IsControl(ch) {
		return 0
	}
	return Key(ch)
}

// Ctrl returns the canonical key for a control character. Terminals
// cannot distinguish Ctrl+I from Tab or Ctrl+M from Enter, for example.
func Ctrl(ch rune) Key {
	return Control(Char(ch))
}

// Alt returns an Alt-modified character.
func Alt(ch rune) Key {
	return AltKey(Char(ch))
}

// AltKey adds the Alt modifier to a key.
func AltKey(k Key) Key {
	return modify(k, ModAlt)
}

// Control adds the Ctrl modifier to a key.
func Control(k Key) Key {
	return modify(k, ModCtrl)
}

// Shift adds the Shift modifier. Shifted letters match uppercase input.
func Shift(k Key) Key {
	return modify(k, ModShift)
}

func modify(k Key, m Modifier) Key {
	m |= k.Mod()
	k &= keyMask
	if k == 0 {
		return 0
	}

	ch := k.Rune()
	if ch != 0 && m&ModCtrl != 0 {
		k = Char(unicode.ToLower(ch))
		if m&ModShift == 0 {
			var alias Key
			switch k {
			case 'i':
				alias = KeyTab
			case '[':
				alias = KeyEsc
			case 'm', 'j':
				alias = KeyEnter
			case 'h', '?':
				alias = KeyBackspace
			case '@':
				k = KeySpace
			}

			if alias != 0 {
				k = alias
				m &^= ModCtrl
			}
		}
	} else if unicode.IsLetter(ch) && m&ModShift != 0 {
		k = Char(unicode.ToUpper(ch))
		m &^= ModShift
	}

	return k | Key(m)<<modOffset
}

// Rune returns the character for a key, or zero for a special key.
func (k Key) Rune() rune {
	if r := rune(k & keyMask); utf8.ValidRune(r) {
		return r
	}
	return 0
}

// Mod returns the modifiers encoded in k.
func (k Key) Mod() Modifier {
	return Modifier(k >> modOffset)
}

func (k Key) printable() bool {
	return k.Rune() != 0 && k.Mod()&(ModCtrl|ModAlt) == 0
}

func (k Key) event() KeyEvent {
	return KeyEvent{
		Key:  k,
		Rune: k.Rune(),
		Mod:  k.Mod(),
	}
}

// String returns the key's name as displayed in shortcut help.
func (k Key) String() string {
	names := [...]string{
		"Enter", "Esc", "Tab", "Backspace", "Delete", "Insert",
		"Up", "Down", "Left", "Right", "Home", "End", "Page Up",
		"Page Down",
	}

	m := k.Mod()
	prefix := ""
	if m&ModCtrl != 0 {
		prefix += "Ctrl+"
	}
	if m&ModAlt != 0 {
		prefix += "Alt+"
	}
	if m&ModShift != 0 {
		prefix += "Shift+"
	}

	k &= keyMask
	switch {
	case k >= KeyEnter && k <= KeyPageDown:
		return prefix + names[k-KeyEnter]
	case k >= KeyF1 && k <= KeyF12:
		return prefix + "F" + strconv.Itoa(int(k-KeyF1)+1)
	case k == KeySpace:
		return prefix + "Space"
	case k.Rune() != 0:
		return prefix + string(k.Rune())
	}

	return ""
}
