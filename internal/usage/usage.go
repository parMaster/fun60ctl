// Package usage names the codes a key can send to the computer: the USB HID
// usages of the Keyboard/Keypad page (0x07). It does no I/O.
package usage

import (
	"fmt"
	"strconv"
	"strings"
)

// Usage is one code a key can send. Name matches the physical key name from
// `fun60ctl keys` where there is one, so a key can be mapped back to itself.
// Hint is the name from the HID Usage Tables spec, plus the Mac and Windows
// names where they differ.
type Usage struct {
	Code    byte
	Name    string
	Hint    string
	Aliases []string
}

// All lists the usages that remap knows by name, in code order. Any other
// usage can be given as a raw code.
var All = func() []Usage {
	var u []Usage
	for i := range 26 {
		c := string(rune('a' + i))
		u = append(u, Usage{Code: byte(0x04 + i), Name: c, Hint: c + " and " + strings.ToUpper(c)})
	}
	shifted := ")!@#$%^&*("
	for i := 1; i <= 10; i++ {
		d := strconv.Itoa(i % 10)
		u = append(u, Usage{Code: byte(0x1D + i), Name: d, Hint: d + " and " + string(shifted[i%10])})
	}
	u = append(u,
		Usage{Code: 0x28, Name: "enter", Hint: "Return (Enter)"},
		Usage{Code: 0x29, Name: "esc", Hint: "Escape"},
		Usage{Code: 0x2A, Name: "backspace", Hint: "Delete (Backspace)"},
		Usage{Code: 0x2B, Name: "tab", Hint: "Tab"},
		Usage{Code: 0x2C, Name: "space", Hint: "Spacebar"},
		Usage{Code: 0x2D, Name: "minus", Hint: "- and _"},
		Usage{Code: 0x2E, Name: "equal", Hint: "= and +"},
		Usage{Code: 0x2F, Name: "lbracket", Hint: "[ and {"},
		Usage{Code: 0x30, Name: "rbracket", Hint: "] and }"},
		Usage{Code: 0x31, Name: "backslash", Hint: `\ and |`},
		Usage{Code: 0x32, Name: "nonus_hash", Hint: "Non-US # and ~ (ISO, next to Enter)"},
		Usage{Code: 0x33, Name: "semicolon", Hint: "; and :"},
		Usage{Code: 0x34, Name: "quote", Hint: `' and "`},
		Usage{Code: 0x35, Name: "grave", Hint: "` and ~"},
		Usage{Code: 0x36, Name: "comma", Hint: ", and <"},
		Usage{Code: 0x37, Name: "period", Hint: ". and >"},
		Usage{Code: 0x38, Name: "slash", Hint: "/ and ?"},
		Usage{Code: 0x39, Name: "caps", Hint: "Caps Lock"},
	)
	for i := 1; i <= 12; i++ {
		f := fmt.Sprintf("F%d", i)
		u = append(u, Usage{Code: byte(0x39 + i), Name: strings.ToLower(f), Hint: f})
	}
	u = append(u,
		Usage{Code: 0x46, Name: "printscreen", Hint: "Print Screen"},
		Usage{Code: 0x47, Name: "scrolllock", Hint: "Scroll Lock"},
		Usage{Code: 0x48, Name: "pause", Hint: "Pause"},
		Usage{Code: 0x49, Name: "insert", Hint: "Insert"},
		Usage{Code: 0x4A, Name: "home", Hint: "Home"},
		Usage{Code: 0x4B, Name: "pageup", Hint: "Page Up"},
		Usage{Code: 0x4C, Name: "delete", Hint: "Delete Forward"},
		Usage{Code: 0x4D, Name: "end", Hint: "End"},
		Usage{Code: 0x4E, Name: "pagedown", Hint: "Page Down"},
		Usage{Code: 0x4F, Name: "right", Hint: "Right Arrow"},
		Usage{Code: 0x50, Name: "left", Hint: "Left Arrow"},
		Usage{Code: 0x51, Name: "down", Hint: "Down Arrow"},
		Usage{Code: 0x52, Name: "up", Hint: "Up Arrow"},
		Usage{Code: 0x53, Name: "numlock", Hint: "Keypad Num Lock and Clear"},
		Usage{Code: 0x54, Name: "kp_slash", Hint: "Keypad /"},
		Usage{Code: 0x55, Name: "kp_asterisk", Hint: "Keypad *"},
		Usage{Code: 0x56, Name: "kp_minus", Hint: "Keypad -"},
		Usage{Code: 0x57, Name: "kp_plus", Hint: "Keypad +"},
		Usage{Code: 0x58, Name: "kp_enter", Hint: "Keypad Enter"},
	)
	for i := 1; i <= 10; i++ {
		d := strconv.Itoa(i % 10)
		u = append(u, Usage{Code: byte(0x58 + i), Name: "kp_" + d, Hint: "Keypad " + d})
	}
	u = append(u,
		Usage{Code: 0x63, Name: "kp_period", Hint: "Keypad . and Delete"},
		Usage{Code: 0x64, Name: "nonus_backslash", Hint: `Non-US \ and | (ISO, next to left Shift)`},
		Usage{Code: 0x65, Name: "menu", Hint: "Application: the Menu key on Windows"},
		Usage{Code: 0x67, Name: "kp_equal", Hint: "Keypad ="},
	)
	for i := 13; i <= 24; i++ {
		f := fmt.Sprintf("F%d", i)
		u = append(u, Usage{Code: byte(0x68 + i - 13), Name: strings.ToLower(f), Hint: f})
	}
	return append(u,
		Usage{Code: 0xE0, Name: "lctrl", Hint: "Left Control"},
		Usage{Code: 0xE1, Name: "lshift", Hint: "Left Shift"},
		Usage{Code: 0xE2, Name: "lalt", Hint: "Left Alt: Left Option on a Mac", Aliases: []string{"lopt"}},
		Usage{Code: 0xE3, Name: "lcmd", Hint: "Left GUI: Left Cmd on a Mac, Left Win on Windows", Aliases: []string{"lwin", "lgui"}},
		Usage{Code: 0xE4, Name: "rctrl", Hint: "Right Control"},
		Usage{Code: 0xE5, Name: "rshift", Hint: "Right Shift"},
		Usage{Code: 0xE6, Name: "ralt", Hint: "Right Alt: Right Option on a Mac", Aliases: []string{"ropt"}},
		Usage{Code: 0xE7, Name: "rcmd", Hint: "Right GUI: Right Cmd on a Mac, Right Win on Windows", Aliases: []string{"rwin", "rgui"}},
	)
}()

var byName, byCode = func() (map[string]byte, map[byte]string) {
	n, c := map[string]byte{}, map[byte]string{}
	for _, u := range All {
		n[u.Name] = u.Code
		for _, a := range u.Aliases {
			n[a] = u.Code
		}
		c[u.Code] = u.Name
	}
	return n, c
}()

// Parse accepts a name or alias ("a", "rcmd", "rwin") or a raw code ("0xE7").
// Code 0 is no key at all, so it's refused.
func Parse(s string) (byte, error) {
	s = strings.ToLower(s)
	if code, ok := byName[s]; ok {
		return code, nil
	}
	if strings.HasPrefix(s, "0x") {
		if n, err := strconv.ParseUint(s[2:], 16, 8); err == nil && n > 0 {
			return byte(n), nil
		}
	}
	return 0, fmt.Errorf("unknown target %q (fun60ctl remap list shows the names; a raw HID code like 0xE7 works too)", s)
}

// Name returns the usage's name, or its raw code when it has none.
func Name(code byte) string {
	if n, ok := byCode[code]; ok {
		return n
	}
	return fmt.Sprintf("0x%02X", code)
}
