package pad

import (
	"math"
	"testing"
	"time"

	"github.com/parMaster/fun60ctl/internal/proto"
)

// Test config: dead zone 0.2 mm, full at 3.4 mm, linear.
func testMapper() *Mapper {
	return NewMapper(Config{
		Sticks:   [stickCount]*Pair{LeftX: {Neg: 1, Pos: 2}},
		Triggers: [triggerCount]*Trigger{LeftTrigger: {Key: 3}, RightTrigger: {Throttle: true, Up: 4, Down: 5, Rate: 10}},
		Deadzone: 0.2, Full: 3.4, Curve: 1,
	})
}

func TestStickPair(t *testing.T) {
	cases := []struct {
		name     string
		neg, pos uint16 // 0.01 mm
		want     int16
	}{
		{"at rest", 0, 0, 0},
		{"inside the dead zone", 0, 20, 0},
		{"full positive", 0, 340, math.MaxInt16},
		{"past full", 0, 365, math.MaxInt16},
		{"full negative", 340, 0, -math.MaxInt16},
		{"half positive", 0, 180, 16384}, // (1.8-0.2)/3.2 = 0.5
		{"both full cancel out", 365, 365, 0},
	}
	for _, c := range cases {
		m := testMapper()
		m.Set(proto.Depth{Key: 1, Travel: c.neg})
		m.Set(proto.Depth{Key: 2, Travel: c.pos})
		if got := m.Update(0).LX; got != c.want {
			t.Errorf("%s: LX = %d, want %d", c.name, got, c.want)
		}
	}
}

func TestCurve(t *testing.T) {
	m := testMapper()
	m.cfg.Curve = 2
	m.Set(proto.Depth{Key: 2, Travel: 180}) // half travel, squared = a quarter
	if got := m.Update(0).LX; got != 8192 {
		t.Errorf("LX = %d, want 8192", got)
	}
}

func TestTrigger(t *testing.T) {
	m := testMapper()
	m.Set(proto.Depth{Key: 3, Travel: 340})
	if got := m.Update(0).LeftTrigger; got != 255 {
		t.Errorf("full press = %d, want 255", got)
	}
	m.Set(proto.Depth{Key: 3, Travel: 0})
	if got := m.Update(0).LeftTrigger; got != 0 {
		t.Errorf("released = %d, want 0", got)
	}
}

func TestThrottle(t *testing.T) {
	m := testMapper()
	tick := 10 * time.Millisecond
	run := func(d time.Duration) uint8 {
		var out Output
		for range int(d / tick) {
			out = m.Update(tick)
		}
		return out.RightTrigger
	}

	m.Set(proto.Depth{Key: 4, Travel: 340}) // full press on up: 10% per second
	if got := run(5 * time.Second); got != 128 {
		t.Errorf("after 5 s at full press = %d, want 128 (50%%)", got)
	}
	m.Set(proto.Depth{Key: 4, Travel: 180}) // half press: 5% per second
	if got := run(2 * time.Second); got != 153 {
		t.Errorf("after 2 more s at half press = %d, want 153 (60%%)", got)
	}
	m.Set(proto.Depth{Key: 4, Travel: 0}) // released: holds
	if got := run(3 * time.Second); got != 153 {
		t.Errorf("released = %d, want 153 (holds)", got)
	}
	m.Set(proto.Depth{Key: 5, Travel: 365}) // full press on down
	if got := run(20 * time.Second); got != 0 {
		t.Errorf("after a long press on down = %d, want 0 (stops at 0)", got)
	}
	m.Set(proto.Depth{Key: 5, Travel: 0})
	m.Set(proto.Depth{Key: 4, Travel: 365})
	if got := run(20 * time.Second); got != 255 {
		t.Errorf("after a long press on up = %d, want 255 (stops at 100%%)", got)
	}
}

func TestButton(t *testing.T) {
	m := NewMapper(Config{Buttons: map[uint16]byte{ButtonA: 6, DpadUp: 7, ButtonB: 7}, Press: 1})
	cases := []struct {
		name   string
		travel uint16 // key 6, 0.01 mm
		want   bool
	}{
		{"at rest", 0, false},
		{"short of the press point", 99, false},
		{"at the press point", 100, true},
		{"back up a little: still down", 91, true},
		{"back up past the gap", 89, false},
		{"near the press point again: still up", 95, false},
		{"full press", 365, true},
		{"released", 0, false},
	}
	for _, c := range cases {
		m.Set(proto.Depth{Key: 6, Travel: c.travel})
		if got := m.Update(0).Buttons&ButtonA != 0; got != c.want {
			t.Errorf("%s: A down = %v, want %v", c.name, got, c.want)
		}
	}

	m.Set(proto.Depth{Key: 7, Travel: 200}) // one key, two buttons
	if got := m.Update(0).Buttons; got != DpadUp|ButtonB {
		t.Errorf("buttons = 0x%04X, want 0x%04X", got, DpadUp|ButtonB)
	}
}

func TestReconfigure(t *testing.T) {
	m := NewMapper(Config{
		Triggers: [triggerCount]*Trigger{
			LeftTrigger:  {Throttle: true, Up: 4, Down: 5, Rate: 100},
			RightTrigger: {Throttle: true, Up: 6, Down: 7, Rate: 100},
		},
		Buttons:  map[uint16]byte{ButtonA: 8, ButtonB: 9},
		Deadzone: 0.2, Full: 3.4, Curve: 1, Press: 1,
	})
	m.Set(proto.Depth{Key: 4, Travel: 340})
	m.Set(proto.Depth{Key: 6, Travel: 340})
	m.Update(300 * time.Millisecond) // both throttles at 30%
	m.Set(proto.Depth{Key: 4, Travel: 0})
	m.Set(proto.Depth{Key: 6, Travel: 0})
	m.Set(proto.Depth{Key: 8, Travel: 200})
	m.Set(proto.Depth{Key: 9, Travel: 200})
	m.Update(0) // A and B down

	m.Reconfigure(Config{
		Sticks: [stickCount]*Pair{LeftX: {Neg: 1, Pos: 8}}, // key 8 still held
		Triggers: [triggerCount]*Trigger{
			LeftTrigger:  {Throttle: true, Up: 4, Down: 5, Rate: 100}, // still a throttle
			RightTrigger: {Key: 6},                                    // not a throttle any more
		},
		Buttons:  map[uint16]byte{ButtonA: 8}, // B no longer mapped
		Deadzone: 0.2, Full: 3.4, Curve: 1, Press: 1,
	})
	out := m.Update(0)
	if out.LeftTrigger != 77 { // 30% of 255
		t.Errorf("left throttle = %d, want 77 (kept)", out.LeftTrigger)
	}
	if out.RightTrigger != 0 {
		t.Errorf("right trigger = %d, want 0 (key 6 is up)", out.RightTrigger)
	}
	if out.Buttons != ButtonA {
		t.Errorf("buttons = 0x%04X, want only A", out.Buttons)
	}
	if out.LX != 18431 { // key depth survives the reload: key 8 at 2.0 mm is (2.0-0.2)/3.2 of the new stick
		t.Errorf("LX = %d, want 18431", out.LX)
	}
}

func TestStickThrottle(t *testing.T) {
	m := NewMapper(Config{
		Sticks:   [stickCount]*Pair{RightY: {Throttle: true, Pos: 4, Neg: 5, Rate: 50}},
		Deadzone: 0.2, Full: 3.4, Curve: 1,
	})
	tick := 10 * time.Millisecond
	run := func(d time.Duration) int16 {
		var out Output
		for range int(d / tick) {
			out = m.Update(tick)
		}
		return out.RY
	}
	if got := m.Update(0).RY; got != -math.MaxInt16 {
		t.Errorf("at start = %d, want %d (0%%: the bottom of the axis)", got, -math.MaxInt16)
	}
	m.Set(proto.Depth{Key: 4, Travel: 340}) // full press on up: 50% per second
	if got := run(time.Second); got != 0 {
		t.Errorf("after 1 s = %d, want 0 (50%%: the center)", got)
	}
	m.Set(proto.Depth{Key: 4, Travel: 0}) // released: holds
	if got := run(time.Second); got != 0 {
		t.Errorf("released = %d, want 0 (holds)", got)
	}
	m.Set(proto.Depth{Key: 4, Travel: 365})
	if got := run(5 * time.Second); got != math.MaxInt16 {
		t.Errorf("after a long press = %d, want %d (100%%)", got, math.MaxInt16)
	}
}

func TestGameDeadzone(t *testing.T) {
	m := NewMapper(Config{
		Sticks:   [stickCount]*Pair{LeftX: {Neg: 1, Pos: 2}, RightY: {Throttle: true, Pos: 4, Neg: 5, Rate: 100}},
		Deadzone: 0.2, Full: 3.4, Curve: 1,
		GameDeadzone: 25,
	})
	cases := []struct {
		name string
		pos  uint16 // key 2, 0.01 mm
		want int16
	}{
		{"at rest: the center", 0, 0},
		{"a touch past the key dead zone: just past the game's", 21, 8269}, // 0.25 + 0.75*(0.01/3.2)
		{"half travel: halfway through what is left", 180, 20479},          // 0.25 + 0.75*0.5
		{"full travel", 340, math.MaxInt16},
	}
	for _, c := range cases {
		m.Set(proto.Depth{Key: 2, Travel: c.pos})
		if got := m.Update(0).LX; got != c.want {
			t.Errorf("%s: LX = %d, want %d", c.name, got, c.want)
		}
	}
	m.Set(proto.Depth{Key: 1, Travel: 340})
	m.Set(proto.Depth{Key: 2, Travel: 0})
	if got := m.Update(0).LX; got != -math.MaxInt16 {
		t.Errorf("full negative: LX = %d, want %d", got, -math.MaxInt16)
	}

	// A stick throttle skips the band too: 40% is 0.2 below the center.
	m.Set(proto.Depth{Key: 4, Travel: 340})
	m.Update(400 * time.Millisecond)
	m.Set(proto.Depth{Key: 4, Travel: 0})
	if got := m.Update(0).RY; got != -13107 { // -(0.25 + 0.75*0.2)
		t.Errorf("throttle at 40%%: RY = %d, want -13107", got)
	}
}

func TestMax(t *testing.T) {
	m := NewMapper(Config{
		Sticks: [stickCount]*Pair{
			LeftX:  {Neg: 1, Pos: 2, Max: 0.6},
			RightY: {Throttle: true, Pos: 4, Neg: 5, Rate: 100, Max: 0.5},
		},
		Triggers: [triggerCount]*Trigger{LeftTrigger: {Key: 3, Max: 0.7}},
		Deadzone: 0.2, Full: 3.4, Curve: 1,
	})
	m.Set(proto.Depth{Key: 2, Travel: 340})
	m.Set(proto.Depth{Key: 3, Travel: 340})
	out := m.Update(0)
	if out.LX != 19660 { // 0.6 of 32767
		t.Errorf("full press with max 60%%: LX = %d, want 19660", out.LX)
	}
	if out.LeftTrigger != 179 { // 0.7 of 255
		t.Errorf("full press with max 70%%: trigger = %d, want 179", out.LeftTrigger)
	}
	m.Set(proto.Depth{Key: 2, Travel: 180})
	if got := m.Update(0).LX; got != 9830 { // half of 60%: max scales the whole slope
		t.Errorf("half press with max 60%%: LX = %d, want 9830", got)
	}

	// A throttle with max 50% stops at 50%, the center of a stick axis.
	m.Set(proto.Depth{Key: 4, Travel: 340})
	for range 200 {
		out = m.Update(10 * time.Millisecond)
	}
	if out.RY != 0 {
		t.Errorf("throttle held long with max 50%%: RY = %d, want 0 (50%%)", out.RY)
	}
}

func TestFollow(t *testing.T) {
	m := NewMapper(Config{
		Sticks:   [stickCount]*Pair{LeftX: {Neg: 1, Pos: 2, Follow: 200}},
		Triggers: [triggerCount]*Trigger{LeftTrigger: {Key: 3, Follow: 100, Max: 0.5}},
		Deadzone: 0.2, Full: 3.4, Curve: 1,
	})
	tick := 10 * time.Millisecond
	run := func(d time.Duration) Output {
		var out Output
		for range int(d / tick) {
			out = m.Update(tick)
		}
		return out
	}

	m.Set(proto.Depth{Key: 2, Travel: 340}) // full press: center to full at 200%/s takes 0.5 s
	if got := m.Update(0).LX; got != 0 {
		t.Errorf("at the press: LX = %d, want 0 (no time has passed)", got)
	}
	if got := run(250 * time.Millisecond).LX; got != 16384 {
		t.Errorf("after 0.25 s: LX = %d, want 16384 (halfway)", got)
	}
	if got := run(time.Second).LX; got != math.MaxInt16 {
		t.Errorf("after 1.25 s: LX = %d, want %d (arrived, and stays)", got, math.MaxInt16)
	}

	m.Set(proto.Depth{Key: 2, Travel: 0})
	m.Set(proto.Depth{Key: 1, Travel: 340}) // full the other way: 1 s for the whole swing
	if got := run(500 * time.Millisecond).LX; got != 0 {
		t.Errorf("0.5 s into a full swing: LX = %d, want 0 (passing the center)", got)
	}
	m.Set(proto.Depth{Key: 1, Travel: 0}) // released at the center: already there
	if got := run(100 * time.Millisecond).LX; got != 0 {
		t.Errorf("released at the center: LX = %d, want 0", got)
	}

	// A small correction is quick: 10% of travel at 200%/s is 0.05 s.
	m.Set(proto.Depth{Key: 2, Travel: 52}) // (0.52-0.2)/3.2 = 10%
	if got := run(50 * time.Millisecond).LX; got != 3277 {
		t.Errorf("small correction after 0.05 s: LX = %d, want 3277 (10%%, arrived)", got)
	}

	// A trigger follows its target, here capped at 50% by max: 0.5 s at 100%/s.
	m.Set(proto.Depth{Key: 3, Travel: 340})
	if got := run(250 * time.Millisecond).LeftTrigger; got != 64 {
		t.Errorf("trigger after 0.25 s = %d, want 64 (25%%)", got)
	}
	if got := run(time.Second).LeftTrigger; got != 128 {
		t.Errorf("trigger after 1.25 s = %d, want 128 (stops at max 50%%)", got)
	}
	m.Set(proto.Depth{Key: 3, Travel: 0}) // released: glides back down
	if got := run(250 * time.Millisecond).LeftTrigger; got != 64 {
		t.Errorf("trigger 0.25 s after release = %d, want 64", got)
	}
}
