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
