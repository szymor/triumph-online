// Package release knows which version of the game this is. A version is a commit: Go writes its hash and
// date into every program that is built from a repository without uncommitted changes.
package release

import (
	"runtime/debug"
	"time"
)

// Version is the short hash of the commit, or empty if it is not known or something was changed since.
// Date is when the commit was made, in seconds since 1970. It tells which of two versions is newer.
var Version, Date = read()

// Page is where players get the game, without the scheme.
const Page = "github.com/szymor/triumph-online/releases"

// Length of a short hash. scripts/release.sh uses the same for the names of the downloads.
const Length = 7

// Name is what to show as the version.
func Name() string {
	if Version == "" {
		return "development version"
	}
	return "version " + Version
}

// Newer reports whether another version was made after this one. It is false if either is not known.
func Newer(version string, date int64) bool {
	return Version != "" && valid(version) && version != Version && date > Date
}

// valid keeps servers from making the game show any text they like.
func valid(version string) bool {
	if len(version) != Length {
		return false
	}
	for _, c := range version {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

func read() (string, int64) {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "", 0
	}
	return find(info.Settings)
}

func find(settings []debug.BuildSetting) (string, int64) {
	values := map[string]string{}
	for _, s := range settings {
		values[s.Key] = s.Value
	}
	date, err := time.Parse(time.RFC3339, values["vcs.time"])
	hash := values["vcs.revision"]
	if err != nil || len(hash) < Length || values["vcs.modified"] != "false" {
		return "", 0
	}
	return hash[:Length], date.Unix()
}
