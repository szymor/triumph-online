package release

import (
	"runtime/debug"
	"testing"
)

func TestNewer(t *testing.T) {
	version, date := Version, Date
	defer func() { Version, Date = version, date }()
	Version, Date = "684605f", 1000
	for _, c := range []struct {
		version string
		date    int64
		want    bool
	}{
		{"0fbd7db", 1001, true}, {"0fbd7db", 1000, false}, {"0fbd7db", 999, false}, {"684605f", 2000, false},
		{"", 2000, false}, {"0.1.0", 2000, false}, {"buy it!", 2000, false}, {"0fbd7db0", 2000, false},
	} {
		if got := Newer(c.version, c.date); got != c.want {
			t.Errorf("Newer(%q, %d) = %v", c.version, c.date, got)
		}
	}
	Version, Date = "", 0
	if Newer("0fbd7db", 1001) {
		t.Error("a development version looks old")
	}
}

func TestFind(t *testing.T) {
	const hash = "684605f0123456789012345678901234567890ab"
	for _, c := range []struct {
		hash, time, modified, want string
		date                       int64
	}{
		{hash, "2026-12-29T02:00:00Z", "false", "684605f", 1798509600},
		{hash, "2026-12-29T02:00:00Z", "true", "", 0},
		{hash, "", "false", "", 0},
		{"", "", "", "", 0},
	} {
		got, date := find([]debug.BuildSetting{{Key: "vcs.revision", Value: c.hash}, {Key: "vcs.time", Value: c.time},
			{Key: "vcs.modified", Value: c.modified}})
		if got != c.want || date != c.date {
			t.Errorf("%+v: got %q, %d", c, got, date)
		}
	}
}
