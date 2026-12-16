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

var stickNames = map[string]int{"left_x": LeftX, "left_y": LeftY, "right_x": RightX, "right_y": RightY}

var triggerNames = map[string]int{"left_trigger": LeftTrigger, "right_trigger": RightTrigger}

// Pair drives one stick axis: Neg pushes it negative, Pos positive.
type Pair struct{ Neg, Pos byte }

// Trigger drives one trigger, either directly from one key's depth, or as a
// throttle that Up and Down move at Rate percent per second.
type Trigger struct {
	Key      byte
	Throttle bool
	Up, Down byte
	Rate     float64
}

// Config maps keys to pad outputs. A nil entry stays at zero.
type Config struct {
	Sticks   [stickCount]*Pair
	Triggers [triggerCount]*Trigger
	Deadzone float64 // mm of travel ignored at the top
	Full     float64 // mm where the output reaches 100%
	Curve    float64 // output = input^Curve
}

const defaultRate = 10

// ParseConfig reads a gamepad config: one "name = value" per line, # starts a comment.
//
//	left_x = a d                                   negative key, positive key
//	left_trigger = space                           depth sets the trigger
//	right_trigger = throttle rshift rctrl rate=10  up key, down key, % per second
//	deadzone = 0.2                                 mm
//	full = 3.4                                     mm
//	curve = 1.0
func ParseConfig(r io.Reader) (Config, error) {
	cfg := Config{Deadzone: 0.2, Full: 3.4, Curve: 1}
	seen := map[string]bool{}
	sc := bufio.NewScanner(r)
	for n := 1; sc.Scan(); n++ {
		line, _, _ := strings.Cut(sc.Text(), "#")
		if strings.TrimSpace(line) == "" {
			continue
		}
		name, value, ok := strings.Cut(line, "=")
		name = strings.ToLower(strings.TrimSpace(name))
		fields := strings.Fields(value)
		if !ok || name == "" || len(fields) == 0 {
			return Config{}, fmt.Errorf("line %d: want name = value, got %q", n, sc.Text())
		}
		if seen[name] {
			return Config{}, fmt.Errorf("line %d: %s is set twice", n, name)
		}
		seen[name] = true
		if err := cfg.set(name, fields); err != nil {
			return Config{}, fmt.Errorf("line %d: %w", n, err)
		}
	}
	if err := sc.Err(); err != nil {
		return Config{}, err
	}
	if cfg.Full <= cfg.Deadzone {
		return Config{}, fmt.Errorf("full (%g mm) must be deeper than deadzone (%g mm)", cfg.Full, cfg.Deadzone)
	}
	return cfg, nil
}

func (c *Config) set(name string, f []string) error {
	if axis, ok := stickNames[name]; ok {
		keys, err := parseKeys(name, f, 2, "a negative and a positive key, like: left_x = a d")
		if err != nil {
			return err
		}
		c.Sticks[axis] = &Pair{Neg: keys[0], Pos: keys[1]}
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
	var dst *float64
	var lo, hi float64
	switch name {
	case "deadzone":
		dst, lo, hi = &c.Deadzone, 0, 4
	case "full":
		dst, lo, hi = &c.Full, 0.1, 4
	case "curve":
		dst, lo, hi = &c.Curve, 0.1, 10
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
	if f[0] != "throttle" {
		keys, err := parseKeys(name, f, 1, "one key, like: left_trigger = space")
		if err != nil {
			return nil, err
		}
		return &Trigger{Key: keys[0]}, nil
	}
	f = f[1:]
	rate := float64(defaultRate)
	if len(f) == 3 {
		v, ok := strings.CutPrefix(f[2], "rate=")
		r, err := strconv.ParseFloat(v, 64)
		if !ok || err != nil || r <= 0 || r > 1000 {
			return nil, fmt.Errorf("%s: want rate=<percent per second>, got %q", name, f[2])
		}
		rate, f = r, f[:2]
	}
	keys, err := parseKeys(name, f, 2, "throttle, an up key, a down key, and an optional rate, like: right_trigger = throttle rshift rctrl rate=10")
	if err != nil {
		return nil, err
	}
	return &Trigger{Throttle: true, Up: keys[0], Down: keys[1], Rate: rate}, nil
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
