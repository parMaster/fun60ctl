package pad

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// Stick axes of an Xbox 360 pad.
const (
	LeftX = iota
	LeftY
	RightX
	RightY
	stickCount
)

// Triggers of an Xbox 360 pad.
const (
	LeftTrigger = iota
	RightTrigger
	triggerCount
)

// Buttons of an Xbox 360 pad, as XUSB_BUTTON bits: the Buttons word of the report.
const (
	DpadUp      uint16 = 0x0001
	DpadDown    uint16 = 0x0002
	DpadLeft    uint16 = 0x0004
	DpadRight   uint16 = 0x0008
	Start       uint16 = 0x0010
	Back        uint16 = 0x0020
	LeftStick   uint16 = 0x0040 // left stick click
	RightStick  uint16 = 0x0080 // right stick click
	LeftBumper  uint16 = 0x0100
	RightBumper uint16 = 0x0200
	Guide       uint16 = 0x0400
	ButtonA     uint16 = 0x1000
	ButtonB     uint16 = 0x2000
	ButtonX     uint16 = 0x4000
	ButtonY     uint16 = 0x8000
)

var buttonNames = map[string]uint16{
	"button_a": ButtonA, "button_b": ButtonB, "button_x": ButtonX, "button_y": ButtonY,
	"button_lb": LeftBumper, "button_rb": RightBumper,
	"button_back": Back, "button_start": Start, "button_guide": Guide,
	"button_lstick": LeftStick, "button_rstick": RightStick,
	"dpad_up": DpadUp, "dpad_down": DpadDown, "dpad_left": DpadLeft, "dpad_right": DpadRight,
}

var stickNames = map[string]int{"left_x": LeftX, "left_y": LeftY, "right_x": RightX, "right_y": RightY}

var triggerNames = map[string]int{"left_trigger": LeftTrigger, "right_trigger": RightTrigger}

// Pair drives one stick axis: Neg pushes it negative, Pos positive. As a
// throttle, Pos moves it up and Neg down at Rate percent per second, over the
// whole axis: 0% is the bottom, where it starts, and 100% the top.
type Pair struct {
	Neg, Pos byte
	Throttle bool
	Rate     float64
	Max      float64 // output at a full press, 0..1; 0 means 1
	Follow   float64 // most % of full travel per second the output moves; 0 is instant
}

// Trigger drives one trigger, either directly from one key's depth, or as a
// throttle that Up and Down move at Rate percent per second.
type Trigger struct {
	Key      byte
	Throttle bool
	Up, Down byte
	Rate     float64
	Max      float64 // output at a full press, 0..1; 0 means 1
	Follow   float64 // most % of full travel per second the output moves; 0 is instant
}

// Config maps keys to pad outputs. A nil entry stays at zero, and a button
// missing from Buttons stays up.
type Config struct {
	Sticks       [stickCount]*Pair
	Triggers     [triggerCount]*Trigger
	Buttons      map[uint16]byte // button bit -> key
	Deadzone     float64         // mm of travel ignored at the top
	Full         float64         // mm where the output reaches 100%
	Curve        float64         // output = input^Curve
	Press        float64         // mm where a button goes down
	GameDeadzone float64         // % of a stick's half travel the game ignores; stick outputs start past it
	Type         Type            // the kind of pad games see
}

// Type is the kind of pad games see. Every type takes the same controls,
// named in Xbox 360 terms; a DualShock 4 gets them at the same places
// (button_a is cross, button_lb is L1, button_guide is PS, and so on).
type Type int

const (
	// Xbox360 is named "Controller (XBOX 360 For Windows)" in games.
	Xbox360 Type = iota
	// DualShock4 is named "Wireless Controller" in games. Some games, like
	// Kerbal Space Program, tell joysticks apart only by name, so a second
	// pad there must be of another type than the first.
	DualShock4
)

var typeNames = map[string]Type{"xbox360": Xbox360, "ds4": DualShock4}

const defaultRate = 10

// MaxPads is how many pads one config can drive: XInput has 4 controller slots.
const MaxPads = 4

// section is the part of a config that belongs to one pad.
type section struct {
	cfg  Config
	seen map[string]bool
	line int // line of the [pad N] header, 0 for the lines above any header
}

func newSection(base Config, line int) *section {
	cfg := Config{Buttons: map[uint16]byte{}, Deadzone: base.Deadzone, Full: base.Full, Curve: base.Curve, Press: base.Press, GameDeadzone: base.GameDeadzone, Type: base.Type}
	return &section{cfg: cfg, seen: map[string]bool{}, line: line}
}

// empty reports whether the config maps no control at all.
func (c *Config) empty() bool {
	for _, s := range c.Sticks {
		if s != nil {
			return false
		}
	}
	for _, t := range c.Triggers {
		if t != nil {
			return false
		}
	}
	return len(c.Buttons) == 0
}

// ParseConfig reads a gamepad config and returns one Config per pad, pad 1
// first. One "name = value" per line, # starts a comment.
//
//	left_x = a d                                   negative key, positive key
//	left_trigger = space                           depth sets the trigger
//	right_trigger = throttle rshift rctrl rate=10  up key, down key, % per second
//	button_a = enter                               one key
//	deadzone = 0.2                                 mm
//	full = 3.4                                     mm
//	curve = 1.0
//	press = 1.0                                    mm
//	type = ds4                                     xbox360 (default) or ds4
//
// A "[pad N]" header, N from 1 to MaxPads, starts the controls of pad N.
// Lines above the first header map pad 1, and their settings are the starting
// point of every pad. A setting under a header changes that pad only.
func ParseConfig(r io.Reader) ([]Config, error) {
	top := newSection(Config{Deadzone: 0.2, Full: 3.4, Curve: 1, Press: 1}, 0)
	pads := map[int]*section{1: top}
	cur := top
	sc := bufio.NewScanner(r)
	for n := 1; sc.Scan(); n++ {
		line, _, _ := strings.Cut(sc.Text(), "#")
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "[") {
			p, err := parseHeader(line)
			if err != nil {
				return nil, fmt.Errorf("line %d: %w", n, err)
			}
			if s := pads[p]; s != nil && (s != top || !top.cfg.empty()) {
				if s == top {
					return nil, fmt.Errorf("line %d: [pad 1] after pad 1's controls: the lines above the first header already map pad 1", n)
				}
				return nil, fmt.Errorf("line %d: [pad %d] appears twice, first on line %d", n, p, s.line)
			}
			cur = newSection(top.cfg, n)
			pads[p] = cur
			continue
		}
		name, value, ok := strings.Cut(line, "=")
		name = strings.ToLower(strings.TrimSpace(name))
		fields := strings.Fields(value)
		if !ok || name == "" || len(fields) == 0 {
			return nil, fmt.Errorf("line %d: want name = value, got %q", n, sc.Text())
		}
		if cur.seen[name] {
			return nil, fmt.Errorf("line %d: %s is set twice", n, name)
		}
		cur.seen[name] = true
		if err := cur.cfg.set(name, fields); err != nil {
			return nil, fmt.Errorf("line %d: %w", n, err)
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}

	last := 1
	for p := range pads {
		last = max(last, p)
	}
	cfgs := make([]Config, last)
	for p := 1; p <= last; p++ {
		s := pads[p]
		where := ""
		if last > 1 {
			where = fmt.Sprintf("pad %d: ", p)
		}
		switch {
		case s == nil:
			return nil, fmt.Errorf("pad %d has no [pad %d] section; pads are numbered from 1 with no gaps", p, p)
		case s.cfg.Full <= s.cfg.Deadzone:
			return nil, fmt.Errorf("%sfull (%g mm) must be deeper than deadzone (%g mm)", where, s.cfg.Full, s.cfg.Deadzone)
		case s.cfg.empty():
			return nil, fmt.Errorf("%sno controls mapped; a pad needs at least one stick axis, trigger or button", where)
		}
		cfgs[p-1] = s.cfg
	}
	return cfgs, nil
}

// parseHeader reads "[pad N]" and returns N.
func parseHeader(line string) (int, error) {
	inner, ok := strings.CutSuffix(line[1:], "]")
	num, isPad := strings.CutPrefix(strings.ToLower(strings.TrimSpace(inner)), "pad")
	p, err := strconv.Atoi(strings.TrimSpace(num))
	if !ok || !isPad || err != nil {
		return 0, fmt.Errorf("want a section header like [pad 2], got %q", line)
	}
	if p < 1 || p > MaxPads {
		return 0, fmt.Errorf("[pad %d]: pads go from 1 to %d, because Windows has %d controller slots", p, MaxPads, MaxPads)
	}
	return p, nil
}

func (c *Config) set(name string, f []string) error {
	if axis, ok := stickNames[name]; ok {
		throttle := f[0] == "throttle"
		if throttle {
			f = f[1:]
		}
		f, o, err := cutOptions(name, f, throttle)
		if err != nil {
			return err
		}
		if throttle {
			keys, err := parseKeys(name, f, 2, throttleHint(name))
			if err != nil {
				return err
			}
			c.Sticks[axis] = &Pair{Throttle: true, Pos: keys[0], Neg: keys[1], Rate: o.rate, Max: o.max}
			return nil
		}
		keys, err := parseKeys(name, f, 2, "a negative and a positive key, and optional max=N and follow=N, like: "+name+" = a d max=60 follow=200")
		if err != nil {
			return err
		}
		c.Sticks[axis] = &Pair{Neg: keys[0], Pos: keys[1], Max: o.max, Follow: o.follow}
		return nil
	}
	if trig, ok := triggerNames[name]; ok {
		t, err := parseTrigger(name, f)
		if err != nil {
			return err
		}
		c.Triggers[trig] = t
		return nil
	}
	if bit, ok := buttonNames[name]; ok {
		keys, err := parseKeys(name, f, 1, "one key, like: button_a = enter")
		if err != nil {
			return err
		}
		c.Buttons[bit] = keys[0]
		return nil
	}
	if name == "type" {
		t, ok := typeNames[strings.ToLower(f[0])]
		if !ok || len(f) != 1 {
			return fmt.Errorf("type must be xbox360 or ds4, got %q", strings.Join(f, " "))
		}
		c.Type = t
		return nil
	}
	var dst *float64
	var lo, hi float64
	switch name {
	case "deadzone":
		dst, lo, hi = &c.Deadzone, 0, 4
	case "full":
		dst, lo, hi = &c.Full, 0.1, 4
	case "curve":
		dst, lo, hi = &c.Curve, 0.1, 10
	case "press":
		dst, lo, hi = &c.Press, 0.2, 4
	case "game_deadzone":
		dst, lo, hi = &c.GameDeadzone, 0, 90
	default:
		return fmt.Errorf("unknown setting %q", name)
	}
	if len(f) != 1 {
		return fmt.Errorf("%s takes one number", name)
	}
	v, err := strconv.ParseFloat(f[0], 64)
	if err != nil || v < lo || v > hi {
		return fmt.Errorf("%s must be a number from %g to %g, got %q", name, lo, hi, f[0])
	}
	*dst = v
	return nil
}

func parseTrigger(name string, f []string) (*Trigger, error) {
	throttle := f[0] == "throttle"
	if throttle {
		f = f[1:]
	}
	f, o, err := cutOptions(name, f, throttle)
	if err != nil {
		return nil, err
	}
	if throttle {
		keys, err := parseKeys(name, f, 2, throttleHint(name))
		if err != nil {
			return nil, err
		}
		return &Trigger{Throttle: true, Up: keys[0], Down: keys[1], Rate: o.rate, Max: o.max}, nil
	}
	keys, err := parseKeys(name, f, 1, "one key, and optional max=N and follow=N, like: "+name+" = space max=70")
	if err != nil {
		return nil, err
	}
	return &Trigger{Key: keys[0], Max: o.max, Follow: o.follow}, nil
}

func throttleHint(name string) string {
	return "throttle, an up key, a down key, and optional rate=N and max=N, like: " + name + " = throttle rshift rctrl rate=10"
}

// axisOptions are the name=value words that can end an axis line.
type axisOptions struct {
	rate   float64 // throttle percent per second at a full press
	max    float64 // output at a full press, 0..1; 0 when not given, which means 1
	follow float64 // % of full travel per second; 0 when not given: instant
}

// cutOptions takes the name=value words off the end of an axis line:
// max=N for any axis, rate=N for a throttle, follow=N for an axis that is not one.
func cutOptions(name string, f []string, throttle bool) ([]string, axisOptions, error) {
	o := axisOptions{rate: defaultRate}
	seen := map[string]bool{}
	for len(f) > 0 {
		word := f[len(f)-1]
		key, value, ok := strings.Cut(word, "=")
		if !ok {
			break
		}
		if seen[key] {
			return nil, o, fmt.Errorf("%s: %s= is set twice", name, key)
		}
		seen[key] = true
		n, err := strconv.ParseFloat(value, 64)
		switch {
		case key == "rate" && !throttle:
			return nil, o, fmt.Errorf("%s: rate= works only with throttle", name)
		case key == "rate":
			if err != nil || n <= 0 || n > 1000 {
				return nil, o, fmt.Errorf("%s: want rate=<percent per second>, got %q", name, word)
			}
			o.rate = n
		case key == "follow" && throttle:
			return nil, o, fmt.Errorf("%s: follow= works only on an axis that is not a throttle; a throttle moves at rate=", name)
		case key == "follow":
			if err != nil || n <= 0 || n > 10000 {
				return nil, o, fmt.Errorf("%s: want follow=<percent of full travel per second>, got %q", name, word)
			}
			o.follow = n
		case key == "max":
			if err != nil || n <= 0 || n > 100 {
				return nil, o, fmt.Errorf("%s: want max=<percent from 1 to 100>, got %q", name, word)
			}
			o.max = n / 100
		default:
			return nil, o, fmt.Errorf("%s: unknown option %q; an axis takes max=N and follow=N, a throttle max=N and rate=N", name, word)
		}
		f = f[:len(f)-1]
	}
	return f, o, nil
}

var errKeyCount = errors.New("wrong number of keys")

func parseKeys(name string, f []string, want int, hint string) ([]byte, error) {
	if len(f) != want {
		return nil, fmt.Errorf("%s: %w: want %s", name, errKeyCount, hint)
	}
	keys := make([]byte, want)
	for i, s := range f {
		k, err := ParseKey(s)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		keys[i] = k
	}
	return keys, nil
}
