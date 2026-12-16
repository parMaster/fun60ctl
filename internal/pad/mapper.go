package pad

import (
	"math"
	"time"

	"github.com/parMaster/fun60ctl/internal/proto"
)

// Output is one Xbox 360 pad state: triggers 0..255, sticks -32767..32767.
type Output struct {
	LeftTrigger, RightTrigger uint8
	LX, LY, RX, RY            int16
}

// Mapper keeps the latest depth of every key and the throttle positions, and
// turns them into pad output.
type Mapper struct {
	cfg      Config
	travel   map[byte]uint16
	throttle [triggerCount]float64 // 0..1
}

// NewMapper starts with every key up and every throttle at 0.
func NewMapper(cfg Config) *Mapper {
	return &Mapper{cfg: cfg, travel: map[byte]uint16{}}
}

// Set records a key's depth from a depth report.
func (m *Mapper) Set(d proto.Depth) { m.travel[d.Key] = d.Travel }

// Update advances the throttles by dt and returns the pad state. The board
// reports only when a key moves, so call it on a timer, not per report:
// a throttle key held still must keep moving the throttle.
func (m *Mapper) Update(dt time.Duration) Output {
	var sticks [stickCount]int16
	for i, p := range m.cfg.Sticks {
		if p != nil {
			v := m.level(p.Pos) - m.level(p.Neg)
			sticks[i] = int16(math.Round(v * math.MaxInt16))
		}
	}
	var trig [triggerCount]uint8
	for i, t := range m.cfg.Triggers {
		switch {
		case t == nil:
		case t.Throttle:
			step := (m.level(t.Up) - m.level(t.Down)) * t.Rate / 100 * dt.Seconds()
			m.throttle[i] = min(max(m.throttle[i]+step, 0), 1)
			trig[i] = uint8(math.Round(m.throttle[i] * math.MaxUint8))
		default:
			trig[i] = uint8(math.Round(m.level(t.Key) * math.MaxUint8))
		}
	}
	return Output{
		LeftTrigger: trig[LeftTrigger], RightTrigger: trig[RightTrigger],
		LX: sticks[LeftX], LY: sticks[LeftY], RX: sticks[RightX], RY: sticks[RightY],
	}
}

// level is a key's press from 0 to 1, after the dead zone, full point and curve.
func (m *Mapper) level(key byte) float64 {
	mm := float64(m.travel[key]) / 100
	v := (mm - m.cfg.Deadzone) / (m.cfg.Full - m.cfg.Deadzone)
	return math.Pow(min(max(v, 0), 1), m.cfg.Curve)
}
