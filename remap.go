package main

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/parMaster/fun60ctl/internal/pad"
	"github.com/parMaster/fun60ctl/internal/proto"
	"github.com/parMaster/fun60ctl/internal/usage"
)

// remapArgs is a parsed `remap <1-4> [key [target]]`.
type remapArgs struct {
	layer  byte // 0-based actuation layer
	whole  bool // no key: show the whole layer
	key    byte // matrix code
	target byte // HID usage; 0 means only show the key
}

// maxKey keeps the key inside the 8 table pages of 16 keys that the board reads.
const maxKey = 8 * proto.ReportLen / 4

func parseRemap(args []string) (remapArgs, error) {
	var r remapArgs
	n, err := strconv.Atoi(args[0])
	if err != nil || n < 1 || n > proto.LayerCount {
		return r, fmt.Errorf("layer %q: want 1-%d", args[0], proto.LayerCount)
	}
	r.layer = byte(n - 1)
	if len(args) == 1 {
		r.whole = true
		return r, nil
	}
	if r.key, err = pad.ParseKey(args[1]); err != nil {
		return r, err
	}
	if int(r.key) >= maxKey {
		return r, fmt.Errorf("key 0x%02X is past the end of the key table (0x%02X)", r.key, maxKey-1)
	}
	if len(args) == 3 {
		if r.target, err = usage.Parse(args[2]); err != nil {
			return r, err
		}
	}
	return r, nil
}

// cmdRemapList prints the targets remap knows by name.
func cmdRemapList() {
	fmt.Println("targets for fun60ctl remap <1-4> <key> <target>; a raw HID code like 0xE7 works too")
	fmt.Println()
	fmt.Printf("  %-16s %-4s  %s\n", "TARGET", "CODE", "KEY")
	for _, u := range usage.All {
		hint := u.Hint
		if len(u.Aliases) > 0 {
			hint += " (also " + strings.Join(u.Aliases, ", ") + ")"
		}
		fmt.Printf("  %-16s 0x%02X  %s\n", u.Name, u.Code, hint)
	}
}

func (b board) readKey(layer, key byte) (proto.Action, error) {
	frame, off := proto.GetKeyPage(layer, key)
	return b.readAction(frame, off)
}

// describeKey says what a key's action sends, in remap's terms.
func describeKey(a proto.Action) string {
	if u, ok := proto.KeyUsage(a); ok {
		return usage.Name(u)
	}
	if a == (proto.Action{}) {
		return "nothing"
	}
	return fmt.Sprintf("an action remap doesn't set (% X)", a[:])
}

func keyLabel(key byte) string {
	if n := pad.KeyName(key); n != "?" {
		return n
	}
	return fmt.Sprintf("0x%02X", key)
}

// writeAttempts: the radio can drop a write, and nothing replies to one, so
// over the dongle a write that didn't land is sent again.
func writeAttempts(b board) int {
	if b.isDongle() {
		return 3
	}
	return 1
}

// cmdRemapLayer shows what every key sends on an actuation layer: the named
// keys in keyboard order, then any unnamed slot that holds something.
func cmdRemapLayer(b board, layer byte) error {
	last := 0
	for _, k := range pad.Keys {
		last = max(last, int(k.Code))
	}
	skip, err := b.replySkip()
	if err != nil {
		return err
	}
	var table []byte
	for p := range last*4/proto.ReportLen + 1 {
		frame, _ := proto.GetKeyPage(layer, byte(p*proto.ReportLen/4))
		page, err := b.readPage(frame, skip)
		if err != nil {
			return err
		}
		table = append(table, page...)
	}
	fmt.Printf("layer %d:\n", layer+1)
	for _, l := range layerLines(table) {
		fmt.Println(l)
	}
	return nil
}

// layerLines formats a Remap table, 4 bytes per key from code 0.
func layerLines(table []byte) []string {
	action := func(code int) proto.Action { return proto.Action(table[code*4 : code*4+4]) }
	var lines []string
	named := map[int]bool{}
	for _, k := range pad.Keys {
		if int(k.Code)*4+4 > len(table) {
			continue
		}
		named[int(k.Code)] = true
		lines = append(lines, fmt.Sprintf("  %-10s → %s", k.Name, describeKey(action(int(k.Code)))))
	}
	for code := range len(table) / 4 {
		if a := action(code); !named[code] && a != (proto.Action{}) {
			lines = append(lines, fmt.Sprintf("  %-10s → %s", fmt.Sprintf("0x%02X", code), describeKey(a)))
		}
	}
	return lines
}

// cmdRemap shows what a key sends on an actuation layer, or makes it send
// another HID usage, then reads it back.
func cmdRemap(b board, r remapArgs) error {
	if r.whole {
		return cmdRemapLayer(b, r.layer)
	}
	cur, err := b.readKey(r.layer, r.key)
	if err != nil {
		return err
	}
	prefix := fmt.Sprintf("layer %d: %s → ", r.layer+1, keyLabel(r.key))
	if r.target == 0 {
		fmt.Println(prefix + describeKey(cur))
		return nil
	}
	if u, ok := proto.KeyUsage(cur); ok && u == r.target {
		fmt.Println(prefix + describeKey(cur) + " (already)")
		return nil
	}
	if err := checkModel(b); err != nil {
		return err
	}
	got := cur
	for range writeAttempts(b) {
		if err := b.send(proto.SetKey(r.layer, r.key, r.target)); err != nil {
			return err
		}
		time.Sleep(fnWriteDelay)
		if got, err = b.readKey(r.layer, r.key); err != nil {
			return fmt.Errorf("sent, but read-back failed: %w", err)
		}
		if u, ok := proto.KeyUsage(got); ok && u == r.target {
			fmt.Println(prefix + describeKey(got))
			return nil
		}
	}
	return fmt.Errorf("asked for %s → %s, but the board reports %s → %s",
		keyLabel(r.key), usage.Name(r.target), keyLabel(r.key), describeKey(got))
}
