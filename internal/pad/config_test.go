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
	cfg, err := ParseConfig(f)
	if err != nil {
		t.Fatal(err)
	}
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
		},
		Triggers: [triggerCount]*Trigger{
			LeftTrigger:  {Key: key("space")},
			RightTrigger: {Throttle: true, Up: key("rshift"), Down: key("rctrl"), Rate: 10},
		},
		Deadzone: 0.2, Full: 3.4, Curve: 1,
	}
	for i := range want.Sticks {
		if (want.Sticks[i] == nil) != (cfg.Sticks[i] == nil) || (want.Sticks[i] != nil && *want.Sticks[i] != *cfg.Sticks[i]) {
			t.Errorf("stick %d = %+v, want %+v", i, cfg.Sticks[i], want.Sticks[i])
		}
	}
	for i := range want.Triggers {
		if *want.Triggers[i] != *cfg.Triggers[i] {
			t.Errorf("trigger %d = %+v, want %+v", i, *cfg.Triggers[i], *want.Triggers[i])
		}
	}
	if cfg.Deadzone != want.Deadzone || cfg.Full != want.Full || cfg.Curve != want.Curve {
		t.Errorf("settings = %g/%g/%g, want %g/%g/%g", cfg.Deadzone, cfg.Full, cfg.Curve, want.Deadzone, want.Full, want.Curve)
	}
}

func TestParseConfigDefaults(t *testing.T) {
	cfg, err := ParseConfig(strings.NewReader("right_trigger = throttle rshift rctrl\n"))
	if err != nil {
		t.Fatal(err)
	}
	if r := cfg.Triggers[RightTrigger].Rate; r != defaultRate {
		t.Errorf("rate = %g, want %d", r, defaultRate)
	}
	if cfg.Deadzone != 0.2 || cfg.Full != 3.4 || cfg.Curve != 1 {
		t.Errorf("defaults = %g/%g/%g", cfg.Deadzone, cfg.Full, cfg.Curve)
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
	}
	for in, want := range cases {
		_, err := ParseConfig(strings.NewReader(in))
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: error %v, want it to contain %q", in, err, want)
		}
	}
}
