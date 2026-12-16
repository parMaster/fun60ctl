package main

import (
	"os"
	"runtime/debug"
	"strings"
	"time"
)

// version is the release tag, set by the release build with
// -ldflags "-X main.version=v1.2.3". Other builds leave it empty.
var version string

// buildVersion describes the binary, from the most to the least exact:
//
//	v1.2.3 (0785b4e, 2026-12-16 03:36 UTC)         a release
//	0785b4e (2026-12-16 03:36 UTC)                 a local build of a commit
//	0785b4e-dirty (built 2026-12-16 22:36 +0200)   a local build with uncommitted changes
//	dev                                            built outside git, or with -buildvcs=false
//
// A dirty build shows when the binary was written instead of the commit
// time, because two dirty builds of one commit share that time.
func buildVersion() string {
	var settings []debug.BuildSetting
	if info, ok := debug.ReadBuildInfo(); ok {
		settings = info.Settings
	}
	var built time.Time
	if exe, err := os.Executable(); err == nil {
		if st, err := os.Stat(exe); err == nil {
			built = st.ModTime()
		}
	}
	return describe(version, settings, built)
}

func describe(tag string, settings []debug.BuildSetting, built time.Time) string {
	var rev, at string
	dirty := false
	for _, s := range settings {
		switch s.Key {
		case "vcs.revision":
			rev = s.Value[:min(7, len(s.Value))]
		case "vcs.time":
			if t, err := time.Parse(time.RFC3339, s.Value); err == nil {
				at = t.UTC().Format("2006-01-02 15:04 UTC")
			}
		case "vcs.modified":
			dirty = s.Value == "true"
		}
	}
	if dirty && rev != "" {
		rev += "-dirty"
		at = ""
		if !built.IsZero() {
			at = "built " + built.Format("2006-01-02 15:04 -0700")
		}
	}
	var detail []string
	if tag != "" && rev != "" {
		detail = append(detail, rev)
	}
	if at != "" {
		detail = append(detail, at)
	}
	name := tag
	if name == "" {
		name = rev
	}
	if name == "" {
		name = "dev"
	}
	if len(detail) == 0 {
		return name
	}
	return name + " (" + strings.Join(detail, ", ") + ")"
}
