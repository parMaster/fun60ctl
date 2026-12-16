package main

import (
	"runtime/debug"
	"testing"
	"time"
)

func TestDescribe(t *testing.T) {
	vcs := func(modified string) []debug.BuildSetting {
		return []debug.BuildSetting{
			{Key: "vcs.revision", Value: "0785b4e1234567890abcdef"},
			{Key: "vcs.time", Value: "2026-12-16T03:36:12Z"},
			{Key: "vcs.modified", Value: modified},
		}
	}
	built := time.Date(2026, 12, 16, 22, 36, 27, 0, time.FixedZone("", 2*3600))
	cases := []struct {
		name     string
		tag      string
		settings []debug.BuildSetting
		built    time.Time
		want     string
	}{
		{"release", "v1.2.3", vcs("false"), built, "v1.2.3 (0785b4e, 2026-12-16 03:36 UTC)"},
		{"local commit", "", vcs("false"), built, "0785b4e (2026-12-16 03:36 UTC)"},
		{"local dirty", "", vcs("true"), built, "0785b4e-dirty (built 2026-12-16 22:36 +0200)"},
		{"dirty, no file time", "", vcs("true"), time.Time{}, "0785b4e-dirty"},
		{"tag without git", "v1.2.3", nil, built, "v1.2.3"},
		{"no git", "", nil, built, "dev"},
	}
	for _, c := range cases {
		if got := describe(c.tag, c.settings, c.built); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}
