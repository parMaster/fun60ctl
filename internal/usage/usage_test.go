package usage

import "testing"

func TestCodesMatchTheSpec(t *testing.T) {
	// Spot checks against the HID Usage Tables, Keyboard/Keypad page.
	want := map[string]byte{
		"a": 0x04, "z": 0x1D, "1": 0x1E, "0": 0x27, "enter": 0x28, "space": 0x2C,
		"grave": 0x35, "caps": 0x39, "f1": 0x3A, "f12": 0x45, "up": 0x52,
		"kp_1": 0x59, "kp_0": 0x62, "menu": 0x65, "f13": 0x68, "f24": 0x73,
		"lctrl": 0xE0, "lcmd": 0xE3, "ralt": 0xE6, "rcmd": 0xE7,
	}
	for name, code := range want {
		if got, err := Parse(name); err != nil || got != code {
			t.Errorf("Parse(%q) = 0x%02X, %v; want 0x%02X", name, got, err, code)
		}
	}
}

func TestNamesAreUnique(t *testing.T) {
	seen := map[string]bool{}
	codes := map[byte]bool{}
	for _, u := range All {
		for _, n := range append([]string{u.Name}, u.Aliases...) {
			if seen[n] {
				t.Errorf("name %q is used twice", n)
			}
			seen[n] = true
		}
		if codes[u.Code] {
			t.Errorf("code 0x%02X is listed twice", u.Code)
		}
		codes[u.Code] = true
	}
}

func TestParse(t *testing.T) {
	for in, want := range map[string]byte{"RWin": 0xE7, "rgui": 0xE7, "0xe7": 0xE7, "0x87": 0x87} {
		if got, err := Parse(in); err != nil || got != want {
			t.Errorf("Parse(%q) = 0x%02X, %v; want 0x%02X", in, got, err, want)
		}
	}
	for _, in := range []string{"", "cmd", "0x0", "0x100", "e7"} {
		if _, err := Parse(in); err == nil {
			t.Errorf("Parse(%q) succeeded, want an error", in)
		}
	}
}

func TestName(t *testing.T) {
	if got := Name(0xE7); got != "rcmd" {
		t.Errorf("Name(0xE7) = %q, want rcmd", got)
	}
	if got := Name(0x87); got != "0x87" {
		t.Errorf("Name(0x87) = %q, want 0x87", got)
	}
}
