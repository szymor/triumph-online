// Package release knows which version of the game this is.
package release

import (
	"strconv"
	"strings"
)

// Version is set by scripts/release.sh, such as "0.1.0". It is empty in any other build.
var Version string

// Page is where players get the game, without the scheme.
const Page = "github.com/szymor/triumph-online/releases"

// Name is what to show as the version.
func Name() string {
	if Version == "" {
		return "development version"
	}
	return "version " + Version
}

// Newer reports whether version a comes after b. Nothing is newer or older than a version that is not a number.
func Newer(a, b string) bool {
	x, ok := parse(a)
	y, fine := parse(b)
	if !ok || !fine {
		return false
	}
	for i := range x {
		if x[i] != y[i] {
			return x[i] > y[i]
		}
	}
	return false
}

func parse(s string) (v [3]int, ok bool) {
	parts := strings.Split(s, ".")
	if len(parts) != len(v) {
		return v, false
	}
	for i, p := range parts {
		n, err := strconv.ParseUint(p, 10, 16)
		if err != nil {
			return v, false
		}
		v[i] = int(n)
	}
	return v, true
}
