package main

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

func TestTheSkillNamesWhatExists(t *testing.T) {
	raw, err := os.ReadFile("../../skill/SKILL.md")
	if err != nil {
		t.Fatal(err)
	}
	said := strings.ReplaceAll(string(raw), "\\\n", " ")
	flags := regexp.MustCompile(`\s--([a-z-]+)`)
	seen := map[string]bool{}
	for _, m := range regexp.MustCompile("august ([a-z-]+)([^`\n]*)").FindAllStringSubmatch(said, -1) {
		if m[1] == "help" {
			continue
		}
		v := verbNamed(m[1])
		if v == nil {
			t.Errorf("there is no command in %q", m[0])
			continue
		}
		seen[v.name] = true
		c := newCall(&app{}, v)
		for _, f := range flags.FindAllStringSubmatch(m[2], -1) {
			if c.flags.Lookup(f[1]) == nil {
				t.Errorf("%s has no flag --%s", v.name, f[1])
			}
		}
	}
	for _, name := range []string{"new", "list", "show", "claim", "comment", "child", "praxis", "answer", "close"} {
		if !seen[name] {
			t.Errorf("the skill does not speak of %s", name)
		}
	}
}
