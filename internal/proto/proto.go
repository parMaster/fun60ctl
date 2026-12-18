// Package proto builds and parses the RY5088 vendor feature reports that stock
// firmware accepts in normal (application) mode. It does no I/O.
package proto

import (
	"errors"
	"fmt"
)

// ReportLen is the size of every vendor feature report, without the report ID.
const ReportLen = 64

// Opcodes used by fun60ctl. A read opcode is its write opcode with the high bit set.
const (
	OpGetInfo    byte = 0x8F
	OpSetProfile byte = 0x04
	OpGetProfile byte = 0x84
	OpSetLED     byte = 0x07
	OpGetLED     byte = 0x87
	OpSetFn      byte = 0x10
	OpGetFn      byte = 0x90
	OpSetKeys    byte = 0x0A // SET_KEYMATRIX: one key of an actuation layer's Remap
	OpGetKeys    byte = 0x8A // GET_KEYMATRIX
	OpFetchReply byte = 0xFC
	OpDepth      byte = 0x1B // depth streaming: the on/off command and each pushed depth report
)

// LayerCount is how many actuation layers the board stores (0..3 on the wire).
const LayerCount = 4

// CustomLightCount is how many custom lighting layers the board stores.
const CustomLightCount = 5

// ModeCustom is the LED mode that shows one of the custom lighting layers.
const ModeCustom byte = 0x0D

// Frame builds a 64-byte report with the Bit7 header checksum:
// bytes 0..7 sum to 0xFF modulo 256, and the checksum sits in byte 7.
func Frame(payload ...byte) [ReportLen]byte {
	var r [ReportLen]byte
	copy(r[:7], payload)
	var sum byte
	for _, b := range r[:7] {
		sum += b
	}
	r[7] = 0xFF - sum
	return r
}

// GetInfo asks for the dev_id and firmware version.
func GetInfo() [ReportLen]byte { return Frame(OpGetInfo) }

// GetLayer asks for the active actuation layer.
func GetLayer() [ReportLen]byte { return Frame(OpGetProfile) }

// SetLayer switches the actuation layer. layer is 0-based (wire value).
func SetLayer(layer byte) ([ReportLen]byte, error) {
	if layer >= LayerCount {
		return [ReportLen]byte{}, fmt.Errorf("layer %d out of range 0..%d", layer, LayerCount-1)
	}
	return Frame(OpSetProfile, layer), nil
}

// FetchReply asks the 2.4 GHz dongle for the keyboard's reply to the last
// command; the next GET_REPORT returns it. Unlike other frames it carries no
// checksum: the vendor app sends FC followed by zeros.
func FetchReply() [ReportLen]byte {
	var r [ReportLen]byte
	r[0] = OpFetchReply
	return r
}

// StreamDepth turns depth streaming on or off. While on, the board pushes a
// depth report for every key that moves, until it gets "off". It keeps
// streaming after the host goes away, so a client must always send "off".
func StreamDepth(on bool) [ReportLen]byte {
	if on {
		return Frame(OpDepth, 1)
	}
	return Frame(OpDepth, 0)
}

// DepthReportID is the input report ID of depth reports. The board also uses
// it for the layer announcement (0F <layer>).
const DepthReportID = 5

// Depth is one key's travel, from a depth report.
type Depth struct {
	Key    byte   // matrix code: column*6 + row
	Travel uint16 // in 0.01 mm: 0 at rest, about 365 at the bottom
}

// ParseDepth decodes a depth report: 1B <travel lo> <travel hi> <key>. The
// buffer may start with report ID 5. It returns false for any other report,
// such as the 0F layer announcement.
func ParseDepth(b []byte) (Depth, bool) {
	if len(b) > 0 && b[0] == DepthReportID {
		b = b[1:]
	}
	if len(b) < 4 || b[0] != OpDepth {
		return Depth{}, false
	}
	return Depth{Key: b[3], Travel: uint16(b[1]) | uint16(b[2])<<8}, true
}

// LED holds the SET_LED / GET_LED params: mode, speed, brightness, options,
// R, G, B. In custom mode the high nibble of options is the custom layer (0-based).
type LED [7]byte

// Custom returns the 0-based custom lighting layer, and whether the board is
// showing one at all rather than a built-in mode.
func (l LED) Custom() (byte, bool) {
	return l[3] >> 4, l[0] == ModeCustom
}

// WithCustom returns l switched to custom lighting layer n (0-based). The low
// nibble of options and every other byte stay as they were.
func (l LED) WithCustom(n byte) LED {
	l[0] = ModeCustom
	l[3] = n<<4 | l[3]&0x0F
	return l
}

// Mode is the LED mode byte: ModeCustom, or a built-in mode.
func (l LED) Mode() byte { return l[0] }

// GetLED asks for the current LED params.
func GetLED() [ReportLen]byte { return Frame(OpGetLED) }

// SetLED writes LED params. Its 7 params fill bytes 1..7, so it uses the Bit8
// checksum instead of Frame's: bytes 0..8 sum to 0xFF, and the checksum sits in byte 8.
func SetLED(l LED) [ReportLen]byte {
	var r [ReportLen]byte
	r[0] = OpSetLED
	copy(r[1:8], l[:])
	var sum byte
	for _, b := range r[:8] {
		sum += b
	}
	r[8] = 0xFF - sum
	return r
}

// ParseLED decodes a GET_LED reply.
func ParseLED(resp []byte) (LED, error) {
	r, err := echoed(resp, OpGetLED, 8)
	if err != nil {
		return LED{}, err
	}
	var l LED
	copy(l[:], r[1:8])
	return l, nil
}

// Info is the decoded GET_INFOR reply.
type Info struct {
	DevID   uint16
	Version string
}

// ErrBadReply means the reply did not echo the expected opcode.
var ErrBadReply = errors.New("unexpected reply")

// echoed returns the reply body starting at the opcode echo. Some platforms
// keep the leading report ID 0 in the buffer, so it tries both shapes.
func echoed(resp []byte, op byte, minLen int) ([]byte, error) {
	if len(resp) >= minLen && resp[0] == op {
		return resp, nil
	}
	if len(resp) >= minLen+1 && resp[0] == 0 && resp[1] == op {
		return resp[1:], nil
	}
	return nil, fmt.Errorf("%w: want echo 0x%02X, got % X", ErrBadReply, op, head(resp))
}

// Echoes reports whether resp starts with op, with or without a leading report ID 0.
func Echoes(resp []byte, op byte) bool {
	_, err := echoed(resp, op, 1)
	return err == nil
}

func head(b []byte) []byte {
	if len(b) > 9 {
		return b[:9]
	}
	return b
}

// ParseInfo decodes a GET_INFOR reply: dev_id is u16 LE in bytes 1..2,
// the version is major in byte 8 and minor in byte 7 (printed as "v306").
func ParseInfo(resp []byte) (Info, error) {
	r, err := echoed(resp, OpGetInfo, 9)
	if err != nil {
		return Info{}, err
	}
	return Info{
		DevID:   uint16(r[1]) | uint16(r[2])<<8,
		Version: fmt.Sprintf("v%d%02d", r[8], r[7]),
	}, nil
}

// ParseLayer decodes a GET_PROFILE reply into the 0-based actuation layer.
func ParseLayer(resp []byte) (byte, error) {
	r, err := echoed(resp, OpGetProfile, 2)
	if err != nil {
		return 0, err
	}
	if r[1] >= LayerCount {
		return 0, fmt.Errorf("%w: layer %d out of range", ErrBadReply, r[1])
	}
	return r[1], nil
}

// FnLayerCount is how many Fn layers the board has. The Mac position of the
// physical switch has its own pair, which fun60ctl leaves alone.
const FnLayerCount = 2

// Action is what a key does: a type byte and three params. All zeros is an empty key.
type Action [4]byte

// SwitchLayerAction switches to an actuation layer (0-based). The vendor app
// shows it as "Switch to Profile N", but doesn't offer it.
func SwitchLayerAction(layer byte) Action { return Action{8, 0, 4, layer} }

// CustomLightAction goes from a built-in lighting mode back to the custom
// lighting layers. The vendor app doesn't know it.
var CustomLightAction = Action{0x0D, 6, 0, 0}

// GetFnPage asks for the page of a Windows Fn layer that holds key, and returns
// the key's offset in it. The reply is 16 actions, with no opcode echo.
func GetFnPage(layer, key byte) (frame [ReportLen]byte, offset int) {
	pos := int(key) * 4
	return Frame(OpGetFn, 0, layer, 0xFF, byte(pos/ReportLen)), pos % ReportLen
}

// SetFnKey sets the action of one key on a Windows Fn layer.
func SetFnKey(layer, key byte, a Action) [ReportLen]byte {
	r := Frame(OpSetFn, 0, layer, key)
	copy(r[8:], a[:])
	return r
}

// GetKeyPage asks for the page of an actuation layer's Remap that holds key,
// and returns the key's offset in it. Like a Fn page, the reply is 16 actions
// with no opcode echo.
func GetKeyPage(layer, key byte) (frame [ReportLen]byte, offset int) {
	pos := int(key) * 4
	return Frame(OpGetKeys, layer, 0xFF, byte(pos/ReportLen)), pos % ReportLen
}

// SetKey makes key on an actuation layer (0-based) send the HID usage u. It
// copies the vendor app's frame byte for byte, including the 1 in byte 5,
// whose meaning is unknown.
func SetKey(layer, key, u byte) [ReportLen]byte {
	r := Frame(OpSetKeys, layer, key, 0, 0, 1)
	a := KeyAction(u)
	copy(r[8:], a[:])
	return r
}

// KeyAction is a key that sends HID usage u. The vendor app puts u in
// byte 1, for modifiers and other keys alike.
func KeyAction(u byte) Action { return Action{0, u, 0, 0} }

// KeyUsage returns the HID usage a key action sends, and false for any other
// action. Stock keys hold the usage in byte 2, and keys the vendor app
// remapped hold it in byte 1.
func KeyUsage(a Action) (byte, bool) {
	switch {
	case a[0] != 0 || a[3] != 0:
		return 0, false
	case a[1] != 0 && a[2] == 0:
		return a[1], true
	case a[1] == 0 && a[2] != 0:
		return a[2], true
	}
	return 0, false
}
