package tui

import (
	"bytes"
	"strconv"
	"strings"
	"unicode/utf8"
)

// MouseEvent describes an SGR mouse report. Coordinates start at zero.
// Buttons 1 through 3 are left, middle and right. 4 and 5 are wheel
// up and wheel down.
type MouseEvent struct {
	X       int
	Y       int
	Button  int
	Mod     Modifier
	Release bool
}

// A decoder belongs to one terminal session. A paste has no timeout.
// Even when oversized, consume through the end marker to avoid treating
// any part of pasted text as keyboard commands.
type decoder struct {
	partial  []byte
	pasting  bool
	paste    []byte
	overflow bool
	skipCSI  bool
}

const (
	pasteStart = "\x1b[200~"
	pasteEnd   = "\x1b[201~"
	maxPaste   = 1 << 20
	maxCSI     = 64
)

func (d *decoder) pending() bool {
	return !d.pasting && len(d.partial) != 0 && d.partial[0] == 27
}

// An incomplete command times out separately from application shortcuts.
// ESC and ESC followed by a single introducer also have standalone forms.
func (d *decoder) flush() []Event {
	if !d.pending() {
		return nil
	}

	b := d.partial
	d.partial = nil
	switch len(b) {
	case 1:
		return []Event{{KeyEvent: KeyEsc.event()}}
	case 2:
		if b[1] == '[' || b[1] == 'O' {
			return []Event{{KeyEvent: Alt(rune(b[1])).event()}}
		}
	}

	return nil
}

func (d *decoder) feed(b []byte) (events []Event) {
	// What was left of the read before is put in front of this one in
	// a buffer of its own. It can hold what was typed or pasted and is
	// cleared when it was decoded, as the caller clears the read.
	var joined []byte
	if len(d.partial) != 0 {
		joined = make([]byte, len(d.partial)+len(b))
		copy(joined[copy(joined, d.partial):], b)
		clear(d.partial)
		d.partial = nil
		b = joined
	}

	// An event takes one byte at least. The slice never has to grow, an
	// array it left behind would keep what was typed.
	events = make([]Event, 0, len(b))
	for len(b) != 0 {
		if d.pasting {
			i := bytes.Index(b, []byte(pasteEnd))
			if i < 0 {
				// Retain only a possible split end marker.
				start := len(b)
				for n := 1; n < len(pasteEnd) && n <= len(b); n++ {
					if string(b[len(b)-n:]) == pasteEnd[:n] {
						start = len(b) - n
					}
				}

				d.addPaste(b[:start])
				b = b[start:]
				break
			}

			d.addPaste(b[:i])
			// The event takes the buffer over and clears it when it
			// was handled.
			events = append(events, Event{
				IsPaste:       true,
				Paste:         d.paste,
				PasteTooLarge: d.overflow,
			})

			d.paste = nil
			d.pasting = false
			d.overflow = false
			b = b[i+len(pasteEnd):]
			continue
		}

		if d.skipCSI {
			if b[0] == 27 {
				d.skipCSI = false
				continue
			}

			d.skipCSI = !isFinal(b[0])
			b = b[1:]
			continue
		}

		if len(b) >= 2 && b[0] == 27 && (b[1] == '[' || b[1] == 'O') {
			// Linux console F1..F5 use ESC [ [ followed by A..E.
			if len(b) >= 3 && b[1] == '[' && b[2] == '[' {
				if len(b) == 3 {
					break
				}

				if b[3] == 27 {
					b = b[3:]
					continue
				}

				if b[3] >= 'A' && b[3] <= 'E' {
					key := KeyF1 + Key(b[3]-'A')
					events = append(events, Event{
						KeyEvent: key.event(),
					})
				}

				b = b[4:]
				continue
			}

			n := 2
			for n < len(b) && n < maxCSI && b[n] != 27 && !isFinal(b[n]) {
				n++
			}

			if n == maxCSI {
				b = b[n:]
				d.skipCSI = true
				continue
			}

			if n == len(b) {
				break
			}

			// A new ESC cancels the incomplete command. In particular,
			// don't lose a paste introducer after a truncated CSI.
			if b[n] == 27 {
				b = b[n:]
				continue
			}

			if string(b[:n+1]) == pasteStart {
				d.pasting = true
			} else {
				event := parseCSI(string(b[2:n]), b[n])
				if event.Key != 0 || event.Mouse != nil {
					events = append(events, event)
				}
			}

			b = b[n+1:]
			continue
		}

		alt := b[0] == 27
		if alt && len(b) > 1 && b[1] == 27 {
			events = append(events, Event{
				KeyEvent: KeyEsc.event(),
			})
			b = b[1:]
			continue
		}

		input := b
		if alt {
			input = b[1:]
		}

		if !utf8.FullRune(input) {
			break
		}

		ch, n := utf8.DecodeRune(input)
		key := decodeRune(ch)
		if alt {
			key = AltKey(key)
		}

		if key != 0 {
			events = append(events, Event{
				KeyEvent: key.event(),
			})
		}

		b = input[n:]
	}

	d.partial = append([]byte(nil), b...)
	clear(joined)

	return
}

// A paste can be a secret. The buffer is cleared when it is outgrown or
// given up, so that only the one the event hands on holds the text.
func (d *decoder) addPaste(b []byte) {
	if d.overflow {
		return
	}

	if len(b) > maxPaste-len(d.paste) {
		clear(d.paste)
		d.paste = nil
		d.overflow = true
		return
	}

	if need := len(d.paste) + len(b); need > cap(d.paste) {
		grown := make([]byte, len(d.paste),
			max(need, max(2*cap(d.paste), 256)))
		copy(grown, d.paste)
		clear(d.paste)
		d.paste = grown
	}

	d.paste = append(d.paste, b...)
}

func decodeRune(ch rune) Key {
	switch {
	case ch == 0:
		return Ctrl(' ')
	case ch < 32:
		return Ctrl('@' + ch)
	case ch == 127:
		return KeyBackspace
	}

	return Char(ch)
}

func isFinal(b byte) bool {
	return b >= 0x40 && b <= 0x7e
}

// parseCSI also recognizes application cursor keys (SS3) since their
// final bytes match the corresponding normal cursor keys.
func parseCSI(params string, final byte) Event {
	if strings.HasPrefix(params, "<") && (final == 'M' || final == 'm') {
		return Event{
			Mouse: parseMouse(params[1:], final == 'm'),
		}
	}

	var args [3]int
	fields := strings.Split(params, ";")
	if len(fields) > len(args) {
		return Event{}
	}

	for i, s := range fields {
		if s == "" {
			continue
		}

		v, err := strconv.ParseUint(s, 10, 21)
		if err != nil {
			return Event{}
		}

		args[i] = int(v)
	}

	// Xterm modifiers encode 1 + a bitmask of Shift, Alt and Ctrl.
	var mod Modifier
	if args[1] > 8 {
		return Event{}
	} else if args[1] > 0 {
		mod = Modifier(args[1] - 1)
	}

	var key Key
	switch final {
	case 'A':
		key = KeyUp
	case 'B':
		key = KeyDown
	case 'C':
		key = KeyRight
	case 'D':
		key = KeyLeft
	case 'H':
		key = KeyHome
	case 'F':
		key = KeyEnd
	case 'P', 'Q', 'R', 'S':
		key = KeyF1 + Key(final-'P')
	case 'Z':
		key = KeyShiftTab
	case 'u':
		if args[0] != 0 {
			key = decodeRune(rune(args[0]))
		}
	case '~':
		if args[0] == 27 && len(fields) == 3 {
			// Xterm modifyOtherKeys
			key = decodeRune(rune(args[2]))
		} else {
			key = tildeKey(args[0])
		}
	}

	return Event{
		KeyEvent: modify(key, mod).event(),
	}
}

func tildeKey(n int) Key {
	switch n {
	case 1, 7:
		return KeyHome
	case 2:
		return KeyInsert
	case 3:
		return KeyDelete
	case 4, 8:
		return KeyEnd
	case 5:
		return KeyPageUp
	case 6:
		return KeyPageDown
	case 11, 12, 13, 14, 15:
		return KeyF1 + Key(n-11)
	case 17, 18, 19, 20, 21:
		return KeyF6 + Key(n-17)
	case 23, 24:
		return KeyF11 + Key(n-23)
	}

	return 0
}

func parseMouse(params string, release bool) *MouseEvent {
	fields := strings.Split(params, ";")
	var args [3]int
	if len(fields) != len(args) {
		return nil
	}

	for i, s := range fields {
		n, err := strconv.ParseUint(s, 10, 16)
		if err != nil {
			return nil
		}

		args[i] = int(n)
	}

	if args[1] == 0 || args[2] == 0 {
		return nil
	}

	code := args[0]
	button := code&3 + 1
	if code&64 != 0 {
		button += 3
	}

	return &MouseEvent{
		X:       args[1] - 1,
		Y:       args[2] - 1,
		Button:  button,
		Mod:     Modifier((code >> 2) & 7),
		Release: release,
	}
}
