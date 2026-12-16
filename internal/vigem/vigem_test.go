package vigem

import (
	"errors"
	"testing"
)

func TestIOCTLCodes(t *testing.T) {
	// CTL_CODE(FILE_DEVICE_BUS_EXTENDER, 0x801 + n, METHOD_BUFFERED, FILE_WRITE_DATA)
	cases := map[string][2]uint32{
		"plugin":      {ioctlPluginTarget, 0x2AA004},
		"unplug":      {ioctlUnplugTarget, 0x2AA008},
		"check":       {ioctlCheckVersion, 0x2AA00C},
		"wait ready":  {ioctlWaitDeviceReady, 0x2AA010},
		"xusb submit": {ioctlXUSBSubmit, 0x2AA808},
		"ds4 submit":  {ioctlDS4Submit, 0x2AA80C},
	}
	for name, c := range cases {
		if c[0] != c[1] {
			t.Errorf("%s = 0x%X, want 0x%X", name, c[0], c[1])
		}
	}
}

func TestStructLayouts(t *testing.T) {
	cases := map[string]struct{ got, want []byte }{
		"check version": {sizeSerial(commonVersion), []byte{8, 0, 0, 0, 1, 0, 0, 0}},
		"plugin target": {pluginTarget(3, Xbox360), []byte{16, 0, 0, 0, 3, 0, 0, 0, 0, 0, 0, 0, 0x5E, 0x04, 0x8E, 0x02}},
		"xusb submit": {
			xusbSubmit(2, Report{Buttons: 0x1000, LeftTrigger: 0x80, RightTrigger: 0xFF, LX: -32767, LY: 1, RX: 0x1234, RY: -1}),
			[]byte{20, 0, 0, 0, 2, 0, 0, 0, 0x00, 0x10, 0x80, 0xFF, 0x01, 0x80, 0x01, 0x00, 0x34, 0x12, 0xFF, 0xFF},
		},
	}
	for name, c := range cases {
		if string(c.got) != string(c.want) {
			t.Errorf("%s = % X, want % X", name, c.got, c.want)
		}
	}
}

func TestBusPath(t *testing.T) {
	if _, err := busPath(nil); !errors.Is(err, ErrNoBus) {
		t.Errorf("no bus: err = %v, want ErrNoBus", err)
	}
	if _, err := busPath([]string{""}); !errors.Is(err, ErrNoBus) {
		t.Errorf("empty path: err = %v, want ErrNoBus", err)
	}
	if p, err := busPath([]string{`\\?\ROOT#SYSTEM#0001#{96e42b22}`}); err != nil || p == "" {
		t.Errorf("one bus: %q, %v", p, err)
	}
}

func TestPluginTargetKinds(t *testing.T) {
	cases := map[Kind][]byte{
		Xbox360:    {0, 0, 0, 0, 0x5E, 0x04, 0x8E, 0x02},
		DualShock4: {2, 0, 0, 0, 0x4C, 0x05, 0xC4, 0x05},
	}
	for k, want := range cases {
		if got := pluginTarget(1, k)[8:]; string(got) != string(want) {
			t.Errorf("kind %d: type and IDs = % X, want % X", k, got, want)
		}
	}
}

func TestDS4Submit(t *testing.T) {
	rest := []byte{20, 0, 0, 0, 7, 0, 0, 0, 0x80, 0x80, 0x80, 0x80, 0x08, 0x00, 0, 0, 0, 0, 0, 0}
	if got := ds4Submit(7, Report{}); string(got) != string(rest) {
		t.Errorf("at rest = % X, want % X", got, rest)
	}

	got := ds4Submit(7, Report{
		Buttons:     xusbA | xusbRightBump | xusbStart | xusbGuide | xusbDpadUp | xusbDpadRight,
		LeftTrigger: 0x40, RightTrigger: 0,
		LX: 32767, LY: 32767, RX: -32767, RY: -32768,
	})
	want := []byte{
		20, 0, 0, 0, 7, 0, 0, 0,
		0xFF, 0x00, 0x00, 0xFF, // LX right, LY up (DS4: 0), RX left, RY down (DS4: 255)
		0x21, 0x26, // hat 1 (north-east) | cross 1<<5; R1 1<<9 | L2 1<<10 | options 1<<13
		0x01,       // PS
		0x40, 0x00, // triggers
		0, 0, 0,
	}
	if string(got) != string(want) {
		t.Errorf("pressed = % X, want % X", got, want)
	}
}

func TestDS4Dpad(t *testing.T) {
	cases := map[uint16]uint16{
		0:                            8,
		xusbDpadUp:                   0,
		xusbDpadUp | xusbDpadRight:   1,
		xusbDpadRight:                2,
		xusbDpadDown | xusbDpadRight: 3,
		xusbDpadDown:                 4,
		xusbDpadDown | xusbDpadLeft:  5,
		xusbDpadLeft:                 6,
		xusbDpadUp | xusbDpadLeft:    7,
		xusbDpadUp | xusbDpadDown:    8, // opposite directions cancel out
	}
	for in, want := range cases {
		if got := ds4Dpad(in); got != want {
			t.Errorf("ds4Dpad(0x%X) = %d, want %d", in, got, want)
		}
	}
}

func TestDS4Axis(t *testing.T) {
	cases := map[int]byte{0: 0x80, 32767: 0xFF, -32767: 0x00, 16384: 0xC0, -16384: 0x40, 40000: 0xFF, -40000: 0x00}
	for in, want := range cases {
		if got := ds4Axis(in); got != want {
			t.Errorf("ds4Axis(%d) = 0x%02X, want 0x%02X", in, got, want)
		}
	}
}
