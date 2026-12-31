package august

import (
	"encoding/json"
	"flag"
	"maps"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

var update = flag.Bool("update", false, "write docs/spec.md")

type row struct {
	Name  string
	Actor map[string]any
	Roles Roles
	Notes []string
	Given map[string]any
	Set   map[string]any
	Want  []string
}

func TestCases(t *testing.T) {
	s := loadSpec(t)
	now := time.Date(2026, 1, 5, 12, 0, 0, 0, time.UTC)
	seen := map[string]bool{}
	for _, r := range readJSON[[]row](t, "testdata/cases.json") {
		t.Run(r.Name, func(t *testing.T) {
			before := readJSON[World](t, "testdata/world.json")
			after := readJSON[World](t, "testdata/world.json")
			patch(t, before, r.Given)
			patch(t, after, r.Given)
			patch(t, after, r.Set)
			roles := r.Roles
			if roles == nil {
				roles = readJSON[Roles](t, "testdata/roles.json")
			}
			var got Report
			if r.Actor == nil {
				got = s.Check(after, roles)
			} else {
				got = s.CheckChange(before, after, roles, nil, actorOf(r.Actor), now)
			}
			rules := []string{}
			for _, b := range got.Breaks {
				rules = append(rules, b.Rule)
				seen[b.Rule] = true
			}
			notes := []string{}
			for _, n := range got.Notes {
				notes = append(notes, n.Rule)
				seen[n.Rule] = true
			}
			if strings.Join(notes, " ") != strings.Join(r.Notes, " ") {
				t.Errorf("notes %v, want %v", notes, r.Notes)
			}
			slices.Sort(rules)
			slices.Sort(r.Want)
			if !slices.Equal(rules, r.Want) {
				t.Errorf("got %v, want %v\n%+v", rules, r.Want, got.Breaks)
			}
			if len(got.Unread) > 0 {
				t.Errorf("unread: %v", got.Unread)
			}
		})
	}
	var named []string
	for _, c := range s.Checks {
		if c.When != "all" {
			named = append(named, c.Name)
		}
	}
	slices.Sort(named)
	if found := slices.Sorted(maps.Keys(seen)); !slices.Equal(found, named) {
		t.Errorf("every check of spec.json has a red case and no other exists\n cases %v\n spec  %v", found, named)
	}
}

func actorOf(body map[string]any) Actor {
	role := asObject(body["role"])
	actor := Actor{Role: Role{text(role["form"]), text(role["name"])}, Figaro: text(body["figaro"]), Person: text(body["person"])}
	held, _ := body["held"].([]any)
	for _, one := range held {
		actor.Held = append(actor.Held, Role{text(asObject(one)["form"]), text(asObject(one)["name"])})
	}
	return actor
}

func TestWhatCannotBeReadIsNamed(t *testing.T) {
	w := readJSON[World](t, "testdata/world.json")
	delete(w, "@00000000000000000000000000000c01")
	delete(w, "@00000000000000000000000000000d01")
	got := loadSpec(t).Check(w, nil)
	want := []string{"@00000000000000000000000000000c01", "@00000000000000000000000000000d01#0000000000d1"}
	if len(got.Breaks) > 0 || !slices.Equal(got.Unread, want) {
		t.Errorf("got %+v, want only unread %v", got, want)
	}
}

func TestSpecNamesOnlyWhatItDefines(t *testing.T) {
	s := loadSpec(t)
	in := func(what string, names, defined []string) {
		for _, n := range names {
			if !slices.Contains(defined, n) {
				t.Errorf("%s: %q is not defined", what, n)
			}
		}
	}
	lists := map[string][]string{"type": s.names("types"), "state": s.names("states"), "result": s.names("results"), "proof": s.names("proofs"), "place": {"root", "child", "inline"}}
	for shape, fields := range s.Shapes {
		for _, f := range fields {
			at := shape + "." + f.Name
			for key, names := range f.Only {
				in(at+" only "+key, names, lists[key])
			}
			if f.Change != nil {
				in(at, f.Change.In, s.names("states"))
				in(at, f.Change.By, s.names("parties"))
			}
			if f.Change != nil && shape == "issue" && s.written(f.Name) {
				t.Errorf("%s has two rules for its change", at)
			}
			if (f.Kind == "object" || f.Kind == "map" && f.Of != "child") && s.Shapes[f.Of] == nil || f.Kind == "enum" && len(s.names(f.Of)) == 0 {
				t.Errorf("%s: %q is not defined", at, f.Of)
			}
		}
	}
	for _, a := range s.Actions {
		in(a.Name, a.From, s.names("states"))
		in(a.Name, a.By, s.names("parties"))
		in(a.Name, a.Results, s.names("results"))
		in(a.Name, a.Types, s.names("types"))
	}
	for _, k := range s.Types {
		in(k.Name, k.DoneBy, s.names("proofs"))
	}
	for _, r := range s.Results {
		in(r.Name, r.Proofs, s.names("proofs"))
	}
}

func TestPageIsTheSpec(t *testing.T) {
	page := renderPage(t)
	if *update {
		if err := os.WriteFile("docs/spec.md", []byte(page), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	have, err := os.ReadFile("docs/spec.md")
	if err != nil || string(have) != page {
		t.Errorf("docs/spec.md is not what spec.json says: go test -run Page -update (%v)", err)
	}
}

func renderPage(t *testing.T) string {
	t.Helper()
	intro, err := os.ReadFile("docs/intro.md")
	if err != nil {
		t.Fatal(err)
	}
	w := readJSON[World](t, "testdata/world.json")
	return string(intro) + loadSpec(t).Page() +
		example(t, "One issue, whole", w, "@00000000000000000000000000000a01", "@00000000000000000000000000000c01") +
		example(t, "One with children, a review and comments", w, "@00000000000000000000000000000b01", "@00000000000000000000000000000b04") +
		example(t, "A question to a person, answered", w, "@00000000000000000000000000000a02")
}

func example(t *testing.T, title string, w World, forms ...string) string {
	t.Helper()
	out := "\n## " + title + "\n"
	for _, form := range forms {
		body, err := json.MarshalIndent(loadSpec(t).Encode(w[form]), "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if len(body) > 6000 {
			t.Fatalf("%s is too long for the page", form)
		}
		out += "\nForm `" + form + "`:\n\n```json\n" + string(body) + "\n```\n"
	}
	return out
}

func loadSpec(t *testing.T) *Spec {
	t.Helper()
	s, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func readJSON[T any](t *testing.T, path string) T {
	t.Helper()
	var out T
	raw, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(raw, &out)
	}
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return out
}

func patch(t *testing.T, w World, changes map[string]any) {
	t.Helper()
	for path, value := range changes {
		value = grown(value)
		keys := strings.Split(path, "/")
		if len(keys) == 1 {
			delete(w, path)
			if value != nil {
				w[path] = value.(map[string]any)
			}
			continue
		}
		at := w[keys[0]]
		for _, key := range keys[1 : len(keys)-1] {
			if at[key] == nil {
				at[key] = map[string]any{}
			}
			at = at[key].(map[string]any)
		}
		last := keys[len(keys)-1]
		if at == nil || value == nil && at[last] == nil || value != nil && reflect.DeepEqual(at[last], value) {
			t.Fatalf("%s changes nothing", path)
		}
		delete(at, last)
		if value != nil {
			at[last] = value
		}
	}
}

func grown(value any) any {
	body, ok := value.(map[string]any)
	if !ok {
		return value
	}
	if n, ok := body["$repeat"].(float64); ok {
		return strings.Repeat("x", int(n))
	}
	out := map[string]any{}
	for key, inner := range body {
		out[key] = grown(inner)
	}
	return out
}
