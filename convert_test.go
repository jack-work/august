package august_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/jack-work/august"
	"github.com/jack-work/august/internal/fake"
)

type oldEntry struct {
	Key   string
	Entry map[string]any
	Want  struct {
		Issue    map[string]any
		Left     []string
		Comments []string
		Children []map[string]any
		Parent   string
		Skipped  string
		Problem  string
	}
}

type oldQueue struct {
	Table   august.Table
	Entries []oldEntry
}

func openQueue(t *testing.T) (*august.Desk, *fake.Forms, oldQueue, string) {
	t.Helper()
	raw, err := os.ReadFile("testdata/old-queue.json")
	if err != nil {
		t.Fatal(err)
	}
	raw = []byte(strings.NewReplacer("$lead", roleForm(1), "$reader", roleForm(2)).Replace(string(raw)))
	var old oldQueue
	if err := json.Unmarshal(raw, &old); err != nil || len(old.Entries) == 0 {
		t.Fatal(len(old.Entries), err)
	}
	d, forms, _ := open(t)
	queue := map[string]any{}
	for _, e := range old.Entries {
		queue[e.Key] = e.Entry
	}
	from, err := forms.Mint(ctx, map[string]any{"name": "old queue", "queue": queue})
	if err != nil {
		t.Fatal(err)
	}
	return d, forms, old, from
}

func convert(t *testing.T, d *august.Desk, from string, table august.Table, write bool) map[string]august.Carried {
	t.Helper()
	got := map[string]august.Carried{}
	if err := d.Convert(ctx, from, table, write, func(one august.Carried) { got[one.Key] = one }); err != nil {
		t.Fatal(err)
	}
	return got
}

func read(got map[string]august.Carried) map[string]string {
	out := map[string]string{}
	for key, one := range got {
		out[key] = one.Digest
	}
	return out
}

func made(t *testing.T, forms *fake.Forms) int {
	t.Helper()
	listed, err := forms.Named(ctx, "august ")
	if err != nil {
		t.Fatal(err)
	}
	return len(listed)
}

func leftOf(one august.Carried) []string {
	left := []string{}
	for _, l := range one.Left {
		left = append(left, l.Field)
	}
	slices.Sort(left)
	return left
}

func TestOldEntriesAreCarriedOver(t *testing.T) {
	d, forms, old, from := openQueue(t)
	was, _ := forms.Read(ctx, from)
	before := made(t, forms)
	check := func(got map[string]august.Carried, write bool) {
		t.Helper()
		for _, e := range old.Entries {
			one, want := got[e.Key], e.Want
			if want.Issue == nil {
				if one.Ref != "" || one.Would != nil || (one.Skipped != "") != (want.Skipped != "") || !strings.Contains(one.Skipped, want.Skipped) ||
					(one.Problem != "") != (want.Problem != "") || !strings.Contains(one.Problem, want.Problem) {
					t.Errorf("%s, writing %v: %+v", e.Key, write, one)
				}
				continue
			}
			if one.Problem != "" || one.Skipped != "" || (one.Ref != "") != write {
				t.Errorf("%s, writing %v: ref %q, skipped %q, problem %q", e.Key, write, one.Ref, one.Skipped, one.Problem)
				continue
			}
			if left := leftOf(one); !slices.Equal(left, want.Left) {
				t.Errorf("%s, writing %v: left %v, want %v", e.Key, write, left, want.Left)
			}
			v := one.Would
			if write {
				shown, err := d.Show(ctx, one.Ref)
				if err != nil {
					t.Fatal(err)
				}
				v = &shown
				if parent := v.Issue["parent"]; want.Parent != "" && parent != got[want.Parent].Ref {
					t.Errorf("%s: parent %v, want %v", e.Key, parent, got[want.Parent].Ref)
				}
			}
			if miss := missing(want.Issue, plain(t, v.Issue)); miss != "" {
				t.Errorf("%s, writing %v: %s", e.Key, write, miss)
			}
			said := []string{}
			comments, _ := v.Issue["comments"].(map[string]any)
			for _, c := range comments {
				said = append(said, c.(map[string]any)["text"].(string))
			}
			slices.Sort(said)
			if want.Comments != nil && !slices.Equal(said, want.Comments) {
				t.Errorf("%s, writing %v: comments %q, want %q", e.Key, write, said, want.Comments)
			}
			if want.Children != nil {
				if len(v.Children) != len(want.Children) || len(v.BlockedBy) != len(want.Children) {
					t.Fatalf("%s, writing %v: %d children, blocked by %v", e.Key, write, len(v.Children), v.BlockedBy)
				}
				for i, child := range want.Children {
					if miss := missing(child, plain(t, v.Children[i].Issue)); miss != "" {
						t.Errorf("%s, writing %v, child: %s", e.Key, write, miss)
					}
				}
			}
		}
	}
	dry := convert(t, d, from, old.Table, false)
	check(dry, false)
	if made(t, forms) != before {
		t.Error("a dry run made forms")
	}

	other := old.Table
	other.Entries = nil
	if convert(t, d, from, other, false)["waits"].Table == dry["waits"].Table {
		t.Error("two tables have one digest")
	}
	for key, one := range convert(t, d, from, old.Table, true) {
		if one.Ref != "" || one.Skipped == "" && one.Problem == "" {
			t.Errorf("%s was written and nobody had read it: %+v", key, one)
		}
	}
	if made(t, forms) != before {
		t.Error("a run without a reading made forms")
	}

	old.Table.Read = read(dry)
	if convert(t, d, from, old.Table, false)["waits"].Table != dry["waits"].Table {
		t.Error("what was read changes the digest of the table")
	}
	written := convert(t, d, from, old.Table, true)
	check(written, true)
	if now, _ := forms.Read(ctx, from); !reflect.DeepEqual(now, was) {
		t.Error("the old queue was changed")
	}
	if got := notes(t, d); len(got) > 0 {
		t.Errorf("notes %v", got)
	}

	after := made(t, forms)
	for key, one := range convert(t, d, from, old.Table, true) {
		if one.Ref != written[key].Ref || one.There != (one.Ref != "") || (one.Problem != "") != (written[key].Problem != "") || !slices.Equal(leftOf(one), leftOf(written[key])) {
			t.Errorf("%s, the second time: %+v, first %+v", key, one, written[key])
		}
	}
	if made(t, forms) != after {
		t.Error("the second run made forms")
	}
}

func TestAnOldEntryThatChangesIsNamed(t *testing.T) {
	d, forms, old, from := openQueue(t)
	old.Table.Read = read(convert(t, d, from, old.Table, false))
	change := func(key, field string, value any) {
		t.Helper()
		b, err := forms.Read(ctx, from)
		if err != nil {
			t.Fatal(err)
		}
		b.Keys["queue"].(map[string]any)[key].(map[string]any)[field] = value
		if err := forms.Put(from, b.Keys); err != nil {
			t.Fatal(err)
		}
	}
	change("bare-stone", "detail", "Said after the reading.")
	got := convert(t, d, from, old.Table, true)
	if one := got["bare-stone"]; one.Ref != "" || !strings.Contains(one.Problem, "nobody has read it") {
		t.Errorf("changed after the dry run: %+v", one)
	}
	if one := got["made-up"]; one.Ref != "" || !strings.Contains(one.Problem, "its parent bare-stone is not carried") {
		t.Errorf("a child of what is not carried: %+v", one)
	}
	change("waits", "claimed_by", map[string]any{"role": "lead"})
	change("waits", "state", "claimed")
	change("only-a-note", "state", "done")
	change("held-sieve", "state", "done")
	change("held-sieve", "moved_to", got["held-sieve"].Ref)
	again := convert(t, d, from, old.Table, true)
	for _, key := range []string{"waits", "only-a-note"} {
		if one := again[key]; one.Ref == "" || !strings.Contains(one.Problem, "CHANGED") {
			t.Errorf("%s changed after it was carried: %+v", key, one)
		}
	}
	if one := again["waits"]; !slices.Contains(leftOf(one), "claimed_by") {
		t.Errorf("what is left of the changed entry: %v", one.Left)
	}
	if one := again["held-sieve"]; one.Ref == "" || one.Problem != "" {
		t.Errorf("closed there with the name of its issue: %+v", one)
	}
}

func TestEveryOtherFieldBecomesAComment(t *testing.T) {
	d, _, old, from := openQueue(t)
	old.Table.Comments = append(old.Table.Comments, "*")
	one := convert(t, d, from, old.Table, false)["made-up"]
	if one.Would == nil || slices.Contains(leftOf(one), "links") {
		t.Fatalf("%+v", one)
	}
	if said := jsonOf(one.Would.Issue["comments"]); !strings.Contains(said, "https://example.invalid/x") {
		t.Errorf("no links in %s", said)
	}
}

func TestWhatIsCarriedIsStoredInTheShape(t *testing.T) {
	d, forms, old, from := openQueue(t)
	old.Table.Read = read(convert(t, d, from, old.Table, false))
	got := convert(t, d, from, old.Table, true)
	for key, want := range map[string]map[string]any{
		"held-sieve": {"type": "WORK", "state": "CLAIMED", "priority": "NOW"},
		"read-it":    {"type": "REVIEW", "state": "NEW"},
		"retold":     {"type": "WORK", "state": "NEW"},
	} {
		form, _, _ := strings.Cut(got[key].Ref, "#")
		b, err := forms.Read(ctx, form)
		if err != nil {
			t.Fatalf("%s: %v", key, err)
		}
		body := b.Keys["august"].(map[string]any)
		if miss := missing(want, body); miss != "" {
			t.Errorf("%s: %s", key, miss)
		}
		children, _ := body["children"].(map[string]any)
		if key == "retold" && len(children) != 2 {
			t.Errorf("%s has %d children, want 2", key, len(children))
		}
		for id, child := range children {
			if item, _ := child.(map[string]any)["item"].(map[string]any); item["state"] != "NEW" {
				t.Errorf("%s, child %s is stored as %v", key, id, child)
			}
		}
	}
}

type powerCut struct {
	*fake.Forms
	left int
}

func (p *powerCut) Mint(ctx context.Context, keys map[string]any) (string, error) {
	if p.left--; p.left < 0 {
		return "", errors.New("the power went")
	}
	return p.Forms.Mint(ctx, keys)
}

func TestACarryingThatStopsGoesOn(t *testing.T) {
	d, forms, old, from := openQueue(t)
	dry := convert(t, d, from, old.Table, false)
	old.Table.Read = read(dry)
	d.Forms = &powerCut{forms, 3}
	convert(t, d, from, old.Table, true)
	d.Forms = forms
	convert(t, d, from, old.Table, true)
	carried := map[string]int{}
	all, err := d.List(ctx, august.Filter{Standing: "all"})
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range all.Issues {
		if c, ok := v.Issue["carried"].(map[string]any); ok {
			carried[c["from"].(string)]++
		}
	}
	for key, one := range dry {
		want := 0
		if one.Would != nil {
			want = 1
		}
		if n := carried[from+" queue."+key]; n != want {
			t.Errorf("%s was carried %d times, want %d", key, n, want)
		}
	}
}

func plain(t *testing.T, body map[string]any) map[string]any {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func missing(want, got map[string]any) string {
	for key, value := range want {
		if inner, ok := value.(map[string]any); ok {
			there, _ := got[key].(map[string]any)
			if miss := missing(inner, there); miss != "" {
				return key + "." + miss
			}
		} else if !reflect.DeepEqual(value, got[key]) {
			return key + ": got " + jsonOf(got[key]) + ", want " + jsonOf(value)
		}
	}
	return ""
}

func jsonOf(v any) string {
	raw, _ := json.Marshal(v)
	return string(raw)
}
