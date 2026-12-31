package august_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/jack-work/august"
	"github.com/jack-work/august/internal/fake"
)

func mill(t *testing.T) (d *august.Desk, forms *fake.Forms, root, well string) {
	t.Helper()
	d, forms, root = open(t)
	for _, owner := range []string{"Mill Lead", "Mill Reader"} {
		if _, err := d.Index(ctx, owner, august.Make); err != nil {
			t.Fatal(err)
		}
	}
	well = must(t)(d.New(ctx, august.Order{Title: "Dig the well", Text: "Done when wet."}))
	item := must(t)(d.New(ctx, august.Order{Parent: root, Title: "Clean", Text: "Bare."}))
	own := must(t)(d.New(ctx, august.Order{Parent: root, Title: "Sew", Text: "Tight.", Own: true}))
	must(t)(d.New(ctx, august.Order{Parent: root, Type: "question", Answerer: "miller", Title: "Sell?", Text: "Soon.", Options: []string{"yes", "no"}}))
	must(t)(d.Edit(ctx, root, august.Edit{Fields: map[string]any{"after": []any{well}, "not_before": "2026-01-05T11:00:00Z"}}))
	must(t)(d.Comment(ctx, root, "Said."))
	must(t)(d.Comment(ctx, item, "Said."))
	must(t)(d.Claim(ctx, own, 0))
	must(t)(d.Review(ctx, own, "log", "mill/sew.log", ""))
	must(t)(d.Claim(ctx, item, 0))
	must(t)(d.Close(ctx, item, august.Closing{Result: "done", Proof: "log", Value: "mill/clean.log"}))
	lead := forms.By
	must(t)(d.Edit(ctx, root, august.Edit{Remove: []string{"after"}}))
	must(t)(d.Claim(ctx, root, 0))
	read := must(t)(d.New(ctx, august.Order{Parent: root, Type: "review", Owner: "Mill Reader", Title: "Read", Text: "Right?", Subject: "mill/sew.log"}))
	forms.By = august.Caller{Figaro: strings.Repeat("b", 32)}
	must(t)(d.Claim(ctx, read, 0))
	forms.By = lead
	return d, forms, root, well
}

func paths(value any, at []string, out *[][]string) {
	body, _ := value.(map[string]any)
	for _, key := range slices.Sorted(maps.Keys(body)) {
		here := append(slices.Clone(at), key)
		*out = append(*out, here)
		paths(body[key], here, out)
	}
}

func put(keys map[string]any, at []string, value any) map[string]any {
	raw, _ := json.Marshal(keys)
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	in := out
	for _, key := range at[:len(at)-1] {
		in = in[key].(map[string]any)
	}
	if value == nil {
		delete(in, at[len(at)-1])
	} else {
		in[at[len(at)-1]] = value
	}
	return out
}

func TestAnyFieldMayBreakAndNothingElseDoes(t *testing.T) {
	d, forms, root, _ := mill(t)
	listed, err := d.List(ctx, august.Filter{Standing: "all"})
	if err != nil || len(listed.Issues) != 6 {
		t.Fatal(len(listed.Issues), err)
	}
	var issues []string
	for _, v := range listed.Issues {
		form, _, _ := strings.Cut(v.Ref, "#")
		if !slices.Contains(issues, form) {
			issues = append(issues, form)
		}
	}
	tried, broke := 0, 0
	for _, form := range issues {
		b, err := forms.Read(ctx, form)
		if err != nil {
			t.Fatal(err)
		}
		var all [][]string
		paths(b.Keys, nil, &all)
		for i, at := range all {
			for n, value := range []any{nil, json.RawMessage("null"), 7.0, "x", map[string]any{}, map[string]any{"mood": "good"}} {
				if n%2 == i%2 {
					continue
				}
				tried++
				if tryBroken(t, forms, form, root, at, value) {
					broke++
				}
				if t.Failed() {
					return
				}
			}
		}
	}
	if tried < 500 || broke < 400 {
		t.Errorf("only %d tried and %d broke", tried, broke)
	}
}

func tryBroken(t *testing.T, forms *fake.Forms, form, root string, at []string, value any) bool {
	what := fmt.Sprintf("%s %s = %v", form, strings.Join(at, "."), value)
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("%s: it crashed: %v", what, r)
		}
	}()
	f := forms.Clone()
	d := &august.Desk{Spec: spec(t), Forms: f, Now: f.Now, NewID: august.RandomID}
	was := entries(t, f, d)
	b, err := f.Read(ctx, form)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Put(form, put(b.Keys, at, value)); err != nil {
		t.Fatal(err)
	}
	l, err := d.List(ctx, august.Filter{Standing: "all"})
	if err != nil {
		t.Errorf("%s: list: %v", what, err)
		return false
	}
	var broken []august.Break
	seen := map[string]bool{}
	for _, v := range l.Issues {
		at, _, _ := strings.Cut(v.Ref, "#")
		seen[at] = true
		broken = append(broken, v.Broken...)
	}
	for _, entry := range was {
		if at := entry["form"].(string); !seen[at] {
			t.Errorf("%s: the list lost %s", what, at)
		}
	}
	for _, owner := range []string{"Mill Lead", "Mill Reader"} {
		if _, err := d.Index(ctx, owner, august.Rebuild); err != nil {
			t.Errorf("%s: index: %v", what, err)
		}
	}
	now := entries(t, f, d)
	for id, entry := range was {
		gone := len(at) >= 3 && at[1] == "children" && at[2] == id && len(at) == 3 || len(at) == 2 && at[1] == "children"
		if now[id] == nil && !gone {
			t.Errorf("%s: the index lost %s", what, id)
		}
		if entry["form"] != form && now[id] != nil && now[id]["broken"] == nil && !reflect.DeepEqual(entry, now[id]) && !moved(at) {
			t.Errorf("%s: a healthy entry changed: %v, now %v", what, entry, now[id])
		}
	}
	r, err := d.Validate(ctx, nil)
	if err != nil {
		t.Errorf("%s: validate: %v", what, err)
	}
	for _, n := range r.Notes {
		if n.Rule == "index_behind" {
			t.Errorf("%s: %v", what, n)
		}
	}
	for _, b := range r.Breaks {
		if !strings.Contains(b.At, " version ") && len(broken) == 0 {
			t.Errorf("%s: list says nothing of %v", what, b)
		}
		if strings.HasPrefix(b.At, "@") && b.Rule != "erased" && slices.ContainsFunc(f.Indexes(), func(i string) bool { return b.At == i }) {
			t.Errorf("%s: the index itself is broken: %v", what, b)
		}
	}
	for _, act := range []func() (string, error){
		func() (string, error) { _, err := d.Show(ctx, form); return "", err },
		func() (string, error) { return d.Claim(ctx, root, 0) },
		func() (string, error) { return d.Comment(ctx, form, "More.") },
		func() (string, error) { return d.GiveUp(ctx, form, "") },
	} {
		_, err := act()
		if err != nil && errors.Is(err, august.ErrNoIssue) && seen[form] && len(broken) > 0 && !strings.Contains(err.Error(), "breaks the spec") {
			t.Errorf("%s: %v, and not that it is broken", what, err)
		}
	}
	return len(broken) > 0
}

func moved(at []string) bool { return len(at) > 1 && at[1] == "children" }

func entries(t *testing.T, f *fake.Forms, d *august.Desk) map[string]map[string]any {
	t.Helper()
	out := map[string]map[string]any{}
	for _, index := range f.Indexes() {
		b, err := f.Read(context.Background(), index)
		if err != nil {
			t.Fatal(err)
		}
		issues, _ := b.Keys["august_index"].(map[string]any)["issues"].(map[string]any)
		for id, entry := range issues {
			out[id] = entry.(map[string]any)
		}
	}
	return out
}

func spec(t *testing.T) *august.Spec {
	t.Helper()
	s, err := august.Load()
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestTheSameDamageEverywhereCrashesNothing(t *testing.T) {
	_, forms, root, _ := mill(t)
	names := map[string]bool{}
	damage := func(f *fake.Forms, name string, value any) {
		listed, _ := f.Named(ctx, "august ")
		for _, l := range listed {
			b, _ := f.Read(ctx, l.Form)
			var all [][]string
			paths(b.Keys["august"], []string{"august"}, &all)
			slices.Reverse(all)
			for _, at := range all {
				last := at[len(at)-1]
				names[last] = true
				if last == name {
					b.Keys = put(b.Keys, at, value)
				}
			}
			if err := f.Put(l.Form, b.Keys); err != nil {
				t.Fatal(err)
			}
		}
	}
	damage(forms.Clone(), "", nil)
	if len(names) < 20 {
		t.Fatalf("only %d fields", len(names))
	}
	for _, name := range slices.Sorted(maps.Keys(names)) {
		for _, value := range []any{nil, map[string]any{}, []any{map[string]any{}}, []any{[]any{}}} {
			f := forms.Clone()
			d := &august.Desk{Spec: spec(t), Forms: f, Now: f.Now, NewID: august.RandomID}
			damage(f, name, value)
			if l, err := d.List(ctx, august.Filter{Standing: "all"}); err != nil || len(l.Issues) == 0 {
				t.Errorf("%s = %v: %d listed, %v", name, value, len(l.Issues), err)
			}
			for _, owner := range []string{"Mill Lead", "Mill Reader"} {
				if _, err := d.Index(ctx, owner, august.Rebuild); err != nil {
					t.Errorf("%s = %v: index: %v", name, value, err)
				}
			}
			if _, err := d.Validate(ctx, nil); err != nil {
				t.Errorf("%s = %v: validate: %v", name, value, err)
			}
			_, _ = d.Claim(ctx, root, 0)
			_, _ = d.Close(ctx, root, august.Closing{Result: "obsolete", Proof: "reason", Value: "No."})
		}
	}
}

func TestAFormThatIsGoneLeavesTheIndexAlone(t *testing.T) {
	d, forms, root, well := mill(t)
	follower := d.Follower(false)
	tick := func() int {
		mended, _, err := follower.Tick(ctx, func(context.Context) error { return nil })
		if err != nil {
			t.Fatal(err)
		}
		return len(mended)
	}
	if got := tick(); got != 0 {
		t.Errorf("%d mended at the start", got)
	}
	was := entries(t, forms, d)
	form, id, _ := strings.Cut(well, "#")
	forms.Kill(form)
	must(t)(d.Comment(ctx, root, "It is dug."))
	if got := tick(); got != 1 {
		t.Errorf("%d mended, want the index of the one that is gone", got)
	}
	now := entries(t, forms, d)
	if now[id] != nil || len(now) != len(was)-1 {
		t.Errorf("%d entries of %d, that of the form: %v", len(now), len(was), now[id])
	}
	for _, v := range now {
		if at := v["form"].(string); at != root[:strings.Index(root, "#")] {
			forms.Kill(at)
		}
	}
	must(t)(d.Comment(ctx, root, "All is gone."))
	tick()
	if _, rootID, _ := strings.Cut(root, "#"); entries(t, forms, d)[rootID] == nil {
		t.Error("the parent went with its children")
	}
	if got := tick(); got != 0 {
		t.Errorf("%d mended with nothing new", got)
	}
	short := must(t)(d.New(ctx, august.Order{Title: "Never seen", Text: "Gone at once."}))
	at, shortID, _ := strings.Cut(short, "#")
	forms.Kill(at)
	must(t)(d.Comment(ctx, root, "Something else happens."))
	tick()
	if entry := entries(t, forms, d)[shortID]; entry != nil {
		t.Errorf("made and gone between two looks, it stays: %v", entry)
	}
}

func TestAShortNameInTheIndexIsMadeWhole(t *testing.T) {
	d, forms, root, _ := mill(t)
	const full = "@12345678000000000000000000000abc"
	form, _, _ := strings.Cut(root, "#")
	b, err := forms.Read(ctx, form)
	if err != nil {
		t.Fatal(err)
	}
	keys := put(put(put(b.Keys, []string{"name"}, "august 0000000000dd"), []string{"august", "id"}, "0000000000dd"), []string{"august", "children"}, nil)
	if err := forms.Put(full, keys); err != nil {
		t.Fatal(err)
	}
	follower := d.Follower(false)
	tick := func() {
		if _, _, err := follower.Tick(ctx, func(context.Context) error { return nil }); err != nil {
			t.Fatal(err)
		}
	}
	tick()
	for _, index := range forms.Indexes() {
		b, _ := forms.Read(ctx, index)
		if entry := entries(t, forms, d)["0000000000dd"]; entry != nil && b.Keys["august_index"].(map[string]any)["issues"].(map[string]any)["0000000000dd"] != nil {
			if err := forms.Put(index, put(b.Keys, []string{"august_index", "issues", "0000000000dd", "form"}, full[:9])); err != nil {
				t.Fatal(err)
			}
		}
	}
	l, err := d.List(ctx, august.Filter{Standing: "all"})
	if err != nil || slices.ContainsFunc(l.Issues, func(v august.View) bool { return len(v.Broken) > 0 }) {
		t.Errorf("listed twice: %v", err)
	}
	must(t)(d.Comment(ctx, root, "Something else."))
	tick()
	if entry := entries(t, forms, d)["0000000000dd"]; entry["form"] != full {
		t.Errorf("the entry is %v", entry)
	}
	if _, err := d.Comment(ctx, full[:9], "Said."); !errors.Is(err, august.ErrInput) || !strings.Contains(err.Error(), full) {
		t.Errorf("a short name: %v", err)
	}
}
