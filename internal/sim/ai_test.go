package sim

import (
	"fmt"
	"strings"
	"testing"
	"testing/fstest"
)

// TestScriptMistakes checks that mistakes in scripts stop the game with a message that says where.
func TestScriptMistakes(t *testing.T) {
	setup(t)
	for name, c := range map[string]struct{ script, want string }{
		"syntax":       {"function troops(all", "ai/a.lua"},
		"unknown name": {"function troops(all)\n\tstrat(all[1])\nend", "ai/a.lua:2: there is no global strat"},
		"unknown unit": {"function troops(all)\n\tcount('Kratte')\nend", "unknown kind Kratte"},
		"field":        {"function troops(all)\n\tall[1].healht = 1\nend", "scripts cannot change healht"},
		"files":        {"function troops(all)\n\tdofile('x')\nend", "ai/a.lua:2"},
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if got := fmt.Sprint(recover()); !strings.Contains(got, c.want) {
					t.Errorf("got %q, want %q", got, c.want)
				}
			}()
			rules := *testRules
			rules.scripts = compile(fstest.MapFS{"ai/a.lua": {Data: []byte(c.script)}})
			New(&rules, testLevel, Config{Players: 1, Difficulty: 3, Cap: 50}).Step(nil)
		})
	}
}
