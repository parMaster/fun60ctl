package pad

import (
	"math"
	"time"

	"github.com/parMaster/fun60ctl/internal/proto"
)

// Output is one Xbox 360 pad state: buttons as XUSB_BUTTON bits, triggers
// 0..255, sticks -32767..32767.
type Output struct {
	Buttons                   uint16
	LeftTrigger, RightTrigger uint8
	LX, LY, RX, RY            int16
}

// Mapper keeps the latest depth of every key and the throttle positions, and
// turns them into pad output.
type Mapper struct {
	cfg      Config
	travel   map[byte]uint16
	throttle [triggerCount]float64 // 0..1
	stickPos [stickCount]float64   // stick throttles, 0..1
	stickNow [stickCount]float64   // plain stick axes, -1..1, as sent
	trigNow  [triggerCount]float64 // plain triggers, 0..1, as sent
	buttons  uint16                // buttons down
}

// releaseGap is how far above the press point a button lets go, in mm, so a
// key held right at the press point doesn't make the button chatter.
const releaseGap = 0.1

// NewMapper starts with every key up and every throttle at 0.
func NewMapper(cfg Config) *Mapper {
	return &Mapper{cfg: cfg, travel: map[byte]uint16{}}
}

// Reconfigure switches to a new config and keeps what the keys and the axes
// are doing: key depths stay, a trigger or stick that is a throttle in both
// configs keeps its position, a plain axis in both glides on from where it is,
// and buttons still mapped stay down until their keys come up. Everything else
// starts from rest.
func (m *Mapper) Reconfigure(cfg Config) {
	for i, p := range cfg.Sticks {
		if old := m.cfg.Sticks[i]; p == nil || !p.Throttle || old == nil || !old.Throttle {
			m.stickPos[i] = 0
		}
		if old := m.cfg.Sticks[i]; p == nil || p.Throttle || old == nil || old.Throttle {
			m.stickNow[i] = 0
		}
	}
	for i, t := range cfg.Triggers {
		if old := m.cfg.Triggers[i]; t == nil || !t.Throttle || old == nil || !old.Throttle {
			m.throttle[i] = 0
		}
		if old := m.cfg.Triggers[i]; t == nil || t.Throttle || old == nil || old.Throttle {
			m.trigNow[i] = 0
		}
	}
	var mapped uint16
	for bit := range cfg.Buttons {
		mapped |= bit
	}
	m.buttons &= mapped
	m.cfg = cfg
}

// Set records a key's depth from a depth report.
func (m *Mapper) Set(d proto.Depth) { m.travel[d.Key] = d.Travel }

// Update advances the throttles by dt and returns the pad state. The board
// reports only when a key moves, so call it on a timer, not per report:
// a throttle key held still must keep moving the throttle.
func (m *Mapper) Update(dt time.Duration) Output {
	var sticks [stickCount]int16
	for i, p := range m.cfg.Sticks {
		switch {
		case p == nil:
		case p.Throttle:
			m.stickPos[i] = m.move(m.stickPos[i], p.Pos, p.Neg, p.Rate, p.Max, dt)
			sticks[i] = m.stick(2*m.stickPos[i] - 1)
		default:
			target := (m.level(p.Pos) - m.level(p.Neg)) * full(p.Max)
			m.stickNow[i] = follow(m.stickNow[i], target, p.Follow, dt)
			sticks[i] = m.stick(m.stickNow[i])
		}
	}
	var trig [triggerCount]uint8
	for i, t := range m.cfg.Triggers {
		switch {
		case t == nil:
		case t.Throttle:
			m.throttle[i] = m.move(m.throttle[i], t.Up, t.Down, t.Rate, t.Max, dt)
			trig[i] = uint8(math.Round(m.throttle[i] * math.MaxUint8))
		default:
			m.trigNow[i] = follow(m.trigNow[i], m.level(t.Key)*full(t.Max), t.Follow, dt)
			trig[i] = uint8(math.Round(m.trigNow[i] * math.MaxUint8))
		}
	}
	for bit, key := range m.cfg.Buttons {
		mm := float64(m.travel[key]) / 100
		switch {
		case mm >= m.cfg.Press:
			m.buttons |= bit
		case mm < m.cfg.Press-releaseGap:
			m.buttons &^= bit
		}
	}
	return Output{
		Buttons:     m.buttons,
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

// move advances a throttle position (0..max): up raises it and down lowers it,
// by rate percent per second at a full press.
func (m *Mapper) move(pos float64, up, down byte, rate, maxPos float64, dt time.Duration) float64 {
	step := (m.level(up) - m.level(down)) * rate / 100 * dt.Seconds()
	return min(max(pos+step, 0), full(maxPos))
}

// stick turns -1..1 into a stick value. Games ignore small moves around a
// stick's center, so with a game dead zone, any move off the center starts
// just past it: a little key travel then moves the game's axis a little,
// instead of nothing.
func (m *Mapper) stick(v float64) int16 {
	if v == 0 {
		return 0
	}
	skip := m.cfg.GameDeadzone / 100
	out := math.Copysign(skip+(1-skip)*math.Abs(v), v)
	return int16(math.Round(out * math.MaxInt16))
}

// full is an axis's output at a full press, from its max= option: 0, for no
// option, is the whole range.
func full(maxOut float64) float64 {
	if maxOut == 0 {
		return 1
	}
	return maxOut
}

// follow moves an axis from now toward target by at most speed percent of
// full travel (rest to a full press) per second. Speed 0 jumps straight there.
func follow(now, target, speed float64, dt time.Duration) float64 {
	if speed == 0 {
		return target
	}
	step := speed / 100 * dt.Seconds()
	return now + min(max(target-now, -step), step)
}
