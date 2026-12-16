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
		"plugin target": {pluginTarget(3), []byte{16, 0, 0, 0, 3, 0, 0, 0, 0, 0, 0, 0, 0x5E, 0x04, 0x8E, 0x02}},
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
