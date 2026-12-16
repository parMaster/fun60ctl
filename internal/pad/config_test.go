package pad

import (
	"os"
	"strings"
	"testing"
)

func TestParsePilotExample(t *testing.T) {
	f, err := os.Open("../../examples/pilot.conf")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	cfgs, err := ParseConfig(f)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfgs) != 1 {
		t.Fatalf("%d pads, want 1", len(cfgs))
	}
	cfg := cfgs[0]
	key := func(name string) byte {
		k, err := ParseKey(name)
		if err != nil {
			t.Fatal(err)
		}
		return k
	}
	want := Config{
		Sticks: [stickCount]*Pair{
			LeftX:  {Neg: key("a"), Pos: key("d")},
			LeftY:  {Neg: key("s"), Pos: key("w")},
			RightX: {Neg: key("q"), Pos: key("e")},
			RightY: {Throttle: true, Pos: key("rshift"), Neg: key("rctrl"), Rate: 25},
		},
		Triggers: [triggerCount]*Trigger{
			LeftTrigger: {Key: key("space")},
		},
		Deadzone: 0.2, Full: 3.4, Curve: 1,
	}
	for i := range want.Sticks {
		if (want.Sticks[i] == nil) != (cfg.Sticks[i] == nil) || (want.Sticks[i] != nil && *want.Sticks[i] != *cfg.Sticks[i]) {
			t.Errorf("stick %d = %+v, want %+v", i, cfg.Sticks[i], want.Sticks[i])
		}
	}
	for i := range want.Triggers {
		if (want.Triggers[i] == nil) != (cfg.Triggers[i] == nil) || (want.Triggers[i] != nil && *want.Triggers[i] != *cfg.Triggers[i]) {
			t.Errorf("trigger %d = %+v, want %+v", i, cfg.Triggers[i], want.Triggers[i])
		}
	}
	if cfg.Deadzone != want.Deadzone || cfg.Full != want.Full || cfg.Curve != want.Curve {
		t.Errorf("settings = %g/%g/%g, want %g/%g/%g", cfg.Deadzone, cfg.Full, cfg.Curve, want.Deadzone, want.Full, want.Curve)
	}
}

func TestParseConfigDefaults(t *testing.T) {
	cfg := parseOne(t, "right_trigger = throttle rshift rctrl\n")
	if r := cfg.Triggers[RightTrigger].Rate; r != defaultRate {
		t.Errorf("rate = %g, want %d", r, defaultRate)
	}
	if cfg.Deadzone != 0.2 || cfg.Full != 3.4 || cfg.Curve != 1 || cfg.Press != 1 {
		t.Errorf("defaults = %g/%g/%g/%g", cfg.Deadzone, cfg.Full, cfg.Curve, cfg.Press)
	}
}

// Every Xbox 360 button has a config name, each on its own XUSB bit.
// 0x0800 is the one bit XUSB leaves unused.
func TestButtonNamesCoverThePad(t *testing.T) {
	var all uint16
	for name, bit := range buttonNames {
		if all&bit != 0 {
			t.Errorf("%s reuses bit 0x%04X", name, bit)
		}
		all |= bit
	}
	if all != 0xF7FF || len(buttonNames) != 15 {
		t.Errorf("buttons cover 0x%04X with %d names, want 0xF7FF with 15", all, len(buttonNames))
	}
}

func TestParseButtons(t *testing.T) {
	cfg := parseOne(t, "button_a = enter\ndpad_up = 0x10\npress = 1.5\n")
	enter, _ := ParseKey("enter")
	if len(cfg.Buttons) != 2 || cfg.Buttons[ButtonA] != enter || cfg.Buttons[DpadUp] != 0x10 {
		t.Errorf("buttons = %v", cfg.Buttons)
	}
	if cfg.Press != 1.5 {
		t.Errorf("press = %g, want 1.5", cfg.Press)
	}
}

func TestParseConfigErrors(t *testing.T) {
	cases := map[string]string{
		"left_x = a dd":                       "line 1: left_x: unknown key",
		"# ok\n\nleft_x = a":                  "line 3: left_x: wrong number of keys",
		"left_stick = a d":                    `line 1: unknown setting "left_stick"`,
		"deadzone = lots":                     "line 1: deadzone must be a number",
		"full = 9":                            "line 1: full must be a number",
		"left_x = a d\nleft_x = q e":          "line 2: left_x is set twice",
		"left_trigger":                        "line 1: want name = value",
		"right_trigger = throttle w s rate=0": "line 1: right_trigger: want rate=",
		"right_trigger = throttle w":          "line 1: right_trigger: wrong number of keys",
		"deadzone = 2\nfull = 1":              "full (1 mm) must be deeper than deadzone (2 mm)",
		"button_a = a b":                      "line 1: button_a: wrong number of keys",
		"button_z = a":                        `line 1: unknown setting "button_z"`,
		"press = 0.1":                         "line 1: press must be a number",
	}
	for in, want := range cases {
		_, err := ParseConfig(strings.NewReader(in))
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: error %v, want it to contain %q", in, err, want)
		}
	}
}

// parseOne parses a config that must map exactly one pad.
func parseOne(t *testing.T, in string) Config {
	t.Helper()
	cfgs, err := ParseConfig(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	if len(cfgs) != 1 {
		t.Fatalf("%d pads, want 1", len(cfgs))
	}
	return cfgs[0]
}

func TestParseSections(t *testing.T) {
	cfgs, err := ParseConfig(strings.NewReader(`
curve = 1.5            # shared by every pad
full = 3.0

[pad 1]
left_x = a d

[ PAD 2 ]              # spacing and case don't matter
left_x = a d           # the same name and keys again, on another pad
right_y = h y
curve = 2              # pad 2 only

[pad3]
button_a = 1
`))
	if err != nil {
		t.Fatal(err)
	}
	if len(cfgs) != 3 {
		t.Fatalf("%d pads, want 3", len(cfgs))
	}
	a, _ := ParseKey("a")
	if p := cfgs[0].Sticks[LeftX]; p == nil || p.Neg != a || cfgs[0].Sticks[RightY] != nil {
		t.Errorf("pad 1 sticks = %+v", cfgs[0].Sticks)
	}
	if cfgs[1].Sticks[LeftX] == nil || cfgs[1].Sticks[RightY] == nil {
		t.Errorf("pad 2 sticks = %+v", cfgs[1].Sticks)
	}
	if len(cfgs[2].Buttons) != 1 || cfgs[2].Sticks[LeftX] != nil {
		t.Errorf("pad 3 = %+v", cfgs[2])
	}
	for i, want := range []float64{1.5, 2, 1.5} {
		if c := cfgs[i]; c.Curve != want || c.Full != 3 || c.Deadzone != 0.2 {
			t.Errorf("pad %d curve/full/deadzone = %g/%g/%g, want %g/3/0.2", i+1, c.Curve, c.Full, c.Deadzone, want)
		}
	}
}

// Lines above the first header map pad 1, so a config without headers is one pad.
func TestParseTopLinesArePad1(t *testing.T) {
	cfgs, err := ParseConfig(strings.NewReader("left_x = a d\n[pad 2]\nleft_x = j l\n"))
	if err != nil {
		t.Fatal(err)
	}
	j, _ := ParseKey("j")
	if len(cfgs) != 2 || cfgs[0].Sticks[LeftX] == nil || cfgs[1].Sticks[LeftX].Neg != j {
		t.Errorf("pads = %+v", cfgs)
	}
}

func TestParseSectionErrors(t *testing.T) {
	cases := map[string]string{
		"":               "no controls mapped",
		"deadzone = 0.3": "no controls mapped",
		"[pad 1]\nleft_x = a d\n[pad 1]\nleft_y = s w": "line 3: [pad 1] appears twice, first on line 1",
		"left_x = a d\n[pad 1]\nleft_y = s w":          "line 2: [pad 1] after pad 1's controls",
		"[pad 2]\nleft_x = a d":                        "pad 1: no controls mapped",
		"left_x = a d\n[pad 3]\nleft_x = j l":          "pad 2 has no [pad 2] section",
		"left_x = a d\n[pad 2]\ncurve = 2":             "pad 2: no controls mapped",
		"[pad 5]":                                      "line 1: [pad 5]: pads go from 1 to 4",
		"[pad 0]":                                      "line 1: [pad 0]: pads go from 1 to 4",
		"[pad]":                                        `line 1: want a section header like [pad 2], got "[pad]"`,
		"[stick 2]":                                    "want a section header like [pad 2]",
		"[pad 2":                                       "want a section header like [pad 2]",
		"left_x = a d\n[pad 2]\nleft_x = j l\nleft_x = q e": "line 4: left_x is set twice",
		"left_x = a d\n[pad 2]\nleft_x = j l\nfull = 0.1":   "pad 2: full (0.1 mm) must be deeper than deadzone (0.2 mm)",
	}
	for in, want := range cases {
		_, err := ParseConfig(strings.NewReader(in))
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: error %v, want it to contain %q", in, err, want)
		}
	}
}

func TestParseKSPExample(t *testing.T) {
	f, err := os.Open("../../examples/ksp.conf")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	cfgs, err := ParseConfig(f)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfgs) != 2 {
		t.Fatalf("%d pads, want 2", len(cfgs))
	}
	for i, want := range [][stickCount]bool{{true, true, true, false}, {true, true, false, true}} {
		for axis, on := range want {
			if (cfgs[i].Sticks[axis] != nil) != on {
				t.Errorf("pad %d axis %d mapped = %v, want %v", i+1, axis, !on, on)
			}
		}
	}
	if cfgs[0].Curve != 1 || cfgs[1].Curve != 1.6 {
		t.Errorf("curves = %g, %g, want 1, 1.6", cfgs[0].Curve, cfgs[1].Curve)
	}
}

func TestParseType(t *testing.T) {
	cfgs, err := ParseConfig(strings.NewReader("left_x = a d\n[pad 2]\ntype = DS4\nleft_x = j l\n"))
	if err != nil {
		t.Fatal(err)
	}
	if cfgs[0].Type != Xbox360 || cfgs[1].Type != DualShock4 {
		t.Errorf("types = %d, %d, want xbox360, ds4", cfgs[0].Type, cfgs[1].Type)
	}
	for _, in := range []string{"type = ps5\nleft_x = a d", "type = ds4 xbox360\nleft_x = a d"} {
		if _, err := ParseConfig(strings.NewReader(in)); err == nil || !strings.Contains(err.Error(), "type must be xbox360 or ds4") {
			t.Errorf("%q: error %v", in, err)
		}
	}
}

func TestParseStickThrottle(t *testing.T) {
	cfg := parseOne(t, "right_y = throttle rshift rctrl rate=25\nleft_y = throttle w s\n")
	up, _ := ParseKey("rshift")
	down, _ := ParseKey("rctrl")
	if p := cfg.Sticks[RightY]; p == nil || *p != (Pair{Throttle: true, Pos: up, Neg: down, Rate: 25}) {
		t.Errorf("right_y = %+v", cfg.Sticks[RightY])
	}
	if p := cfg.Sticks[LeftY]; p == nil || !p.Throttle || p.Rate != defaultRate {
		t.Errorf("left_y = %+v, want a throttle at the default rate", cfg.Sticks[LeftY])
	}
	for in, want := range map[string]string{
		"right_y = throttle w":          "right_y: wrong number of keys",
		"right_y = throttle w s rate=x": "right_y: want rate=",
	} {
		if _, err := ParseConfig(strings.NewReader(in)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: error %v, want %q", in, err, want)
		}
	}
}

func TestParseGameDeadzone(t *testing.T) {
	cfgs, err := ParseConfig(strings.NewReader("game_deadzone = 26.5\nleft_x = a d\n[pad 2]\nleft_x = j l\ngame_deadzone = 0\n"))
	if err != nil {
		t.Fatal(err)
	}
	if cfgs[0].GameDeadzone != 26.5 || cfgs[1].GameDeadzone != 0 {
		t.Errorf("game_deadzone = %g, %g, want 26.5, 0", cfgs[0].GameDeadzone, cfgs[1].GameDeadzone)
	}
	if _, err := ParseConfig(strings.NewReader("game_deadzone = 95\nleft_x = a d")); err == nil || !strings.Contains(err.Error(), "game_deadzone must be a number from 0 to 90") {
		t.Errorf("95: error %v", err)
	}
}

func TestParseMax(t *testing.T) {
	cfg := parseOne(t, `
left_x = a d max=60
right_y = throttle rshift rctrl max=90 rate=33
left_trigger = space max=70
right_trigger = throttle w s rate=5
`)
	if p := cfg.Sticks[LeftX]; p.Max != 0.6 || p.Throttle {
		t.Errorf("left_x = %+v, want max 0.6", p)
	}
	if p := cfg.Sticks[RightY]; p.Max != 0.9 || p.Rate != 33 || !p.Throttle {
		t.Errorf("right_y = %+v, want a throttle, rate 33, max 0.9 (options in any order)", p)
	}
	if tr := cfg.Triggers[LeftTrigger]; tr.Max != 0.7 {
		t.Errorf("left_trigger = %+v, want max 0.7", tr)
	}
	if tr := cfg.Triggers[RightTrigger]; tr.Max != 0 || tr.Rate != 5 {
		t.Errorf("right_trigger = %+v, want no max, rate 5", tr)
	}

	for in, want := range map[string]string{
		"left_x = a d max=0":                   "left_x: want max=<percent from 1 to 100>",
		"left_x = a d max=120":                 "left_x: want max=<percent from 1 to 100>",
		"left_x = a d max=x":                   "left_x: want max=",
		"left_x = a d rate=10":                 "left_x: rate= works only with throttle",
		"left_trigger = space rate=10":         "left_trigger: rate= works only with throttle",
		"left_x = a d speed=10":                `left_x: unknown option "speed=10"`,
		"left_x = a d max=50 max=60":           "left_x: max= is set twice",
		"left_x = a max=60":                    "left_x: wrong number of keys",
		"right_y = throttle w s rate=5 rate=6": "right_y: rate= is set twice",
		"left_trigger = space max=50 extra":    "left_trigger: wrong number of keys",
	} {
		if _, err := ParseConfig(strings.NewReader(in)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: error %v, want %q", in, err, want)
		}
	}
}

func TestParseFollow(t *testing.T) {
	cfg := parseOne(t, "left_x = a d follow=200 max=80\nleft_trigger = space follow=50\n")
	if p := cfg.Sticks[LeftX]; p.Follow != 200 || p.Max != 0.8 {
		t.Errorf("left_x = %+v, want follow 200, max 0.8", p)
	}
	if tr := cfg.Triggers[LeftTrigger]; tr.Follow != 50 {
		t.Errorf("left_trigger = %+v, want follow 50", tr)
	}
	for in, want := range map[string]string{
		"left_x = a d follow=0":                        "left_x: want follow=<percent of full travel per second>",
		"left_x = a d follow=fast":                     "left_x: want follow=",
		"right_y = throttle w s follow=100":            "right_y: follow= works only on an axis that is not a throttle",
		"right_trigger = throttle w s rate=5 follow=9": "right_trigger: follow= works only on an axis that is not a throttle",
	} {
		if _, err := ParseConfig(strings.NewReader(in)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: error %v, want %q", in, err, want)
		}
	}
}

func TestParseMSFSExample(t *testing.T) {
	f, err := os.Open("../../examples/msfs.conf")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	cfgs, err := ParseConfig(f)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfgs) != 1 || cfgs[0].Type != DualShock4 {
		t.Fatalf("pads = %d, type %d, want one DS4", len(cfgs), cfgs[0].Type)
	}
	c := cfgs[0]
	if p := c.Sticks[LeftX]; p == nil || p.Max != 0.7 || p.Follow != 100 {
		t.Errorf("left_x = %+v, want max 70%%, follow 100", p)
	}
	if p := c.Sticks[RightY]; p == nil || !p.Throttle || p.Rate != 60 {
		t.Errorf("right_y = %+v, want a throttle at rate 60", p)
	}
	if c.Triggers[LeftTrigger] == nil || c.Curve != 4 {
		t.Errorf("brakes %+v, curve %g", c.Triggers[LeftTrigger], c.Curve)
	}
}
