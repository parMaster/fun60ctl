package pad

import "testing"

func TestMeasuredKeyCodes(t *testing.T) {
	// Codes read from the board's depth stream.
	measured := map[string]byte{
		"q": 0x08, "w": 0x0E, "e": 0x14, "r": 0x1A, "t": 0x20, "y": 0x26,
		"a": 0x09, "s": 0x0F, "d": 0x15, "f": 0x1B, "space": 0x29,
		"tab": 0x02, "lwin": 0x11, "lalt": 0x17, "ralt": 0x41, "rshift": 0x4C, "rctrl": 0x53,
	}
	for name, code := range measured {
		got, err := ParseKey(name)
		if err != nil || got != code {
			t.Errorf("ParseKey(%q) = 0x%02X, %v; want 0x%02X", name, got, err, code)
		}
		if n := KeyName(code); n != name {
			t.Errorf("KeyName(0x%02X) = %q, want %q", code, n, name)
		}
	}
}

func TestParseKey(t *testing.T) {
	cases := map[string]byte{"Space": 0x29, "0x29": 0x29, "0X4D": 0x4D, "RShift": 0x4C}
	for in, want := range cases {
		if got, err := ParseKey(in); err != nil || got != want {
			t.Errorf("ParseKey(%q) = 0x%02X, %v; want 0x%02X", in, got, err, want)
		}
	}
	for _, in := range []string{"", "shift", "0x", "0x100", "29"} {
		if _, err := ParseKey(in); err == nil {
			t.Errorf("ParseKey(%q) succeeded, want an error", in)
		}
	}
}

func TestKeyNameUnknown(t *testing.T) {
	if n := KeyName(0x00); n != "?" {
		t.Errorf("KeyName(0x00) = %q, want ?", n)
	}
}
