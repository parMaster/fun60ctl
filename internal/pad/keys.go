// Package pad turns key depth into gamepad axes: it parses the gamepad config,
// names keys, and maps depths to sticks and triggers. It does no I/O.
package pad

import (
	"fmt"
	"strconv"
	"strings"
)

// The board numbers keys by matrix position: code = column*6 + row. Row 1 is
// the number row and row 5 the bottom row. Tab, Q, W, E, R, T, Y, A, S, D, F,
// Space, left Win, left Alt, right Alt, right Shift and right Ctrl were
// measured; the rest follow the usual 60% matrix, where the ISO key next to
// left Shift takes column 1. The Win key sits in column 2, not 1.
// `fun60ctl keys` shows the real code of any key.
var rows = [...][]string{
	1: {"esc", "1", "2", "3", "4", "5", "6", "7", "8", "9", "0", "minus", "equal", "backspace"},
	2: {"tab", "q", "w", "e", "r", "t", "y", "u", "i", "o", "p", "lbracket", "rbracket", "backslash"},
	3: {"caps", "a", "s", "d", "f", "g", "h", "j", "k", "l", "semicolon", "quote", "", "enter"},
	4: {"lshift", "", "z", "x", "c", "v", "b", "n", "m", "comma", "period", "slash", "rshift", ""},
	5: {"lctrl", "", "lwin", "lalt", "", "", "space", "", "", "", "ralt", "fn", "menu", "rctrl"},
}

// Key is one physical key: its matrix code and its name.
type Key struct {
	Code byte
	Name string
}

var (
	codeByName = map[string]byte{}
	nameByCode = map[byte]string{}
	// Keys lists the named keys row by row, left to right.
	Keys []Key
)

func init() {
	for row, keys := range rows {
		for col, name := range keys {
			if name == "" {
				continue
			}
			code := byte(col*6 + row)
			codeByName[name] = code
			nameByCode[code] = name
			Keys = append(Keys, Key{code, name})
		}
	}
}

// KeyName returns the key's name, or "?" for a code missing from the table.
func KeyName(code byte) string {
	if n, ok := nameByCode[code]; ok {
		return n
	}
	return "?"
}

// ParseKey accepts a key name ("a", "space", "rshift") or a raw code ("0x29").
func ParseKey(s string) (byte, error) {
	s = strings.ToLower(s)
	if code, ok := codeByName[s]; ok {
		return code, nil
	}
	if strings.HasPrefix(s, "0x") {
		if n, err := strconv.ParseUint(s[2:], 16, 8); err == nil {
			return byte(n), nil
		}
	}
	return 0, fmt.Errorf("unknown key %q (use a name like a, space, rshift, or a code like 0x29 from fun60ctl keys)", s)
}
