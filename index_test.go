package august_test

import (
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jack-work/august"
	"github.com/jack-work/august/internal/fake"
)

func indexOf(t *testing.T, d *august.Desk, owner string) map[string]any {
	t.Helper()
	all, err := d.Index(ctx, owner, august.Compare)
	if err != nil {
		t.Fatal(err)
	}
	if len(all[0].Differs) > 0 {
		t.Errorf("the index of %s is behind: %v", owner, all[0].Differs)
	}
	b, err := d.Forms.Read(ctx, all[0].Form)
	if err != nil {
		t.Fatal(err)
	}
	issues, _ := b.Keys["august_index"].(map[string]any)["issues"].(map[string]any)
	return issues
}

func TestTheIndexFollowsEachChange(t *testing.T) {
	d, _, root := open(t)
	now := d.Now()
	d.Now = func() time.Time { return now }
	for _, owner := range []string{"Mill Lead", "Mill Reader"} {
		if _, err := d.Index(ctx, owner, august.Make); err != nil {
			t.Fatal(err)
		}
	}
	id := func(ref string) string { return ref[strings.IndexByte(ref, '#')+1:] }
	entry := func(owner, ref string) map[string]any {
		t.Helper()
		if len(d.Behind) > 0 {
			t.Fatalf("behind: %v", d.Behind)
		}
		e, _ := indexOf(t, d, owner)[id(ref)].(map[string]any)
		return e
	}
	if entry("Mill Lead", root)["state"] != "new" {
		t.Error("what was there before is not in a new index")
	}
	inline := must(t)(d.New(ctx, august.Order{Parent: root, Title: "Clean", Text: "Bare."}))
	own := must(t)(d.New(ctx, august.Order{Parent: root, Title: "Read", Text: "Clean?", Own: true, Type: "review", Subject: "mill/stones", Owner: "Mill Reader"}))
	if got := entry("Mill Lead", inline); got["parent"] != root || got["form"] != root[:33] {
		t.Errorf("an inline item: %v", got)
	}
	if entry("Mill Lead", own) != nil || entry("Mill Reader", own)["parent"] != root {
		t.Error("a child of another owner stands in that owner's index, with its parent")
	}
	if got, want := entry("Mill Lead", root)["children"], []any{inline, own}; !reflect.DeepEqual(got, want) {
		t.Errorf("children %v, want all of them, also of another owner: %v", got, want)
	}
	must(t)(d.Claim(ctx, inline, 0))
	if got := entry("Mill Lead", inline); got["until"] == nil || got["holder"].(map[string]any)["figaro"] == nil {
		t.Errorf("a claim: %v", got)
	}
	moved := must(t)(d.MoveOut(ctx, inline))
	if got := entry("Mill Lead", moved); got["form"] != moved[:33] || got["parent"] != root {
		t.Errorf("moved out: %v", got)
	}
	must(t)(d.Edit(ctx, root, august.Edit{Owner: "Mill Reader"}))
	if entry("Mill Lead", root) != nil || entry("Mill Reader", root) == nil {
		t.Error("an issue that was handed over changes its index")
	}
	must(t)(d.Close(ctx, moved, august.Closing{Result: "done", Proof: "log", Value: "mill/stones.log"}))
	if got := entry("Mill Lead", moved); got["result"] != "done" || got["closed_at"] == nil || got["holder"] != nil {
		t.Errorf("closed: %v", got)
	}
	now = now.AddDate(0, 0, 8)
	must(t)(d.New(ctx, august.Order{Title: "Paint", Text: "Red."}))
	if entry("Mill Lead", moved) != nil {
		t.Error("a closed issue is still in the index after 8 days")
	}
	must(t)(d.Comment(ctx, moved, "Still clean."))
	if entry("Mill Lead", moved) != nil {
		t.Error("a comment brings an issue back that was closed 8 days ago")
	}
}

func meanwhile(d *august.Desk, forms *fake.Forms, title string) {
	forms.Meanwhile = func(f *fake.Forms) error {
		f.Meanwhile = nil
		_, err := d.New(ctx, august.Order{Title: title, Text: "Now."})
		return err
	}
}

func TestAnIssueMadeDuringARepairIsInTheIndex(t *testing.T) {
	d, forms, root := open(t)
	if _, err := d.Index(ctx, "Mill Lead", august.Make); err != nil {
		t.Fatal(err)
	}
	writes := 0
	forms.Meanwhile = func(*fake.Forms) error {
		if writes++; writes == 2 {
			return errors.New("the power went")
		}
		return nil
	}
	must(t)(d.Claim(ctx, root, 0))
	meanwhile(d, forms, "Made during the repair")
	if _, err := d.Index(ctx, "Mill Lead", august.Rebuild); err != nil {
		t.Fatal(err)
	}
	if forms.Meanwhile != nil {
		t.Fatal("the repair wrote nothing")
	}
	if got := indexOf(t, d, "Mill Lead"); len(got) != 2 {
		t.Errorf("%d issues in the index, want 2", len(got))
	}
}

func TestAnIssueMadeWhileTheIndexIsMadeIsInIt(t *testing.T) {
	d, forms, _ := open(t)
	meanwhile(d, forms, "Made during the first filling")
	fill := forms.Meanwhile
	forms.Meanwhile = func(f *fake.Forms) error {
		if err := fill(f); err != nil {
			return err
		}
		meanwhile(d, forms, "Made while the role is pointed to it")
		return nil
	}
	if _, err := d.Index(ctx, "Mill Lead", august.Make); err != nil {
		t.Fatal(err)
	}
	if got := indexOf(t, d, "Mill Lead"); len(got) != 3 || forms.Meanwhile != nil {
		t.Errorf("%d issues in the index, want 3", len(got))
	}
}

func TestAnIndexThatIsGoneIsMadeAgain(t *testing.T) {
	d, forms, _ := open(t)
	b, _ := forms.Read(ctx, roleForm(1))
	b.Keys["august-index"] = "@" + strings.Repeat("9", 32)
	if err := forms.Put(roleForm(1), b.Keys); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Index(ctx, "Mill Lead", august.Make); err != nil {
		t.Fatal(err)
	}
	if got := indexOf(t, d, "Mill Lead"); len(got) != 1 {
		t.Errorf("%d issues in the index, want 1", len(got))
	}
}

func TestAnIndexThatIsBehindIsNamedAndRepaired(t *testing.T) {
	d, forms, root := open(t)
	if _, err := d.Index(ctx, "Mill Lead", august.Make); err != nil {
		t.Fatal(err)
	}
	writes := 0
	forms.Meanwhile = func(*fake.Forms) error {
		if writes++; writes == 2 {
			return errors.New("the power went")
		}
		return nil
	}
	must(t)(d.Claim(ctx, root, 0))
	forms.Meanwhile = nil
	if issue(t, d, root)["state"] != "claimed" || len(d.Behind) != 1 {
		t.Fatalf("the issue is the truth and the lag is told: %v", d.Behind)
	}
	if got := notes(t, d); !slices.Equal(got, []string{"index_behind"}) {
		t.Errorf("notes %v", got)
	}
	if _, err := d.Index(ctx, "Mill Lead", august.Rebuild); err != nil {
		t.Fatal(err)
	}
	if got := notes(t, d); len(got) > 0 {
		t.Errorf("notes %v after the repair", got)
	}
}

func TestTwoWhoWriteAtOnceLeaveTheIndexRight(t *testing.T) {
	d, forms, root := open(t)
	if _, err := d.Index(ctx, "Mill Lead", august.Make); err != nil {
		t.Fatal(err)
	}
	writes := 0
	forms.Meanwhile = func(f *fake.Forms) error {
		if writes++; writes != 2 {
			return nil
		}
		keep := f.Meanwhile
		f.Meanwhile = nil
		defer func() { f.Meanwhile = keep }()
		_, err := d.Edit(ctx, root, august.Edit{Fields: map[string]any{"priority": "now"}})
		return err
	}
	must(t)(d.Claim(ctx, root, 0))
	for _, e := range indexOf(t, d, "Mill Lead") {
		if e := e.(map[string]any); e["priority"] != "now" || e["state"] != "claimed" {
			t.Errorf("the index says %v", e)
		}
	}
}

func TestFormsNobodyNamesAreNoted(t *testing.T) {
	d, forms, _ := open(t)
	if _, err := d.Index(ctx, "Mill Lead", august.Make); err != nil {
		t.Fatal(err)
	}
	for _, keys := range []map[string]any{
		{"name": "august index Mill Lead", "august_index": map[string]any{"spec": 1, "owner": map[string]any{"form": roleForm(1), "name": "Mill Lead"}}},
		{"name": "august text", "august_blob": map[string]any{"spec": 1, "text": "left behind"}},
	} {
		if _, err := forms.Mint(ctx, keys); err != nil {
			t.Fatal(err)
		}
	}
	if got := notes(t, d); !slices.Equal(got, []string{"second_index", "loose_text"}) {
		t.Errorf("notes %v", got)
	}
}

func notes(t *testing.T, d *august.Desk) []string {
	t.Helper()
	r, err := d.Validate(ctx, nil)
	if err != nil || len(r.Breaks) > 0 {
		t.Fatalf("breaks %v, err %v", r.Breaks, err)
	}
	var out []string
	for _, n := range r.Notes {
		out = append(out, n.Rule)
	}
	return out
}

type oldQueue struct {
	Table   august.Table
	Entries []struct {
		Key   string
		Entry map[string]any
		Want  struct {
			Issue   map[string]any
			Left    []string
			Skipped string
			Problem string
		}
	}
}

func TestOldEntriesAreCarriedOver(t *testing.T) {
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
	was, _ := forms.Read(ctx, from)
	for _, write := range []bool{false, true} {
		got := map[string]august.Carried{}
		all, err := d.Convert(ctx, from, old.Table, write)
		if err != nil {
			t.Fatal(err)
		}
		for _, one := range all {
			got[one.Key] = one
		}
		for _, e := range old.Entries {
			one, left := got[e.Key], []string{}
			for _, l := range one.Left {
				left = append(left, l.Field)
			}
			slices.Sort(left)
			if e.Want.Issue != nil && !slices.Equal(left, e.Want.Left) {
				t.Errorf("%s, writing %v: left %v, want %v", e.Key, write, left, e.Want.Left)
			}
			if (one.Skipped != "") != (e.Want.Skipped != "") || !strings.Contains(one.Skipped, e.Want.Skipped) ||
				(one.Problem != "") != (e.Want.Problem != "") || !strings.Contains(one.Problem, e.Want.Problem) {
				t.Errorf("%s, writing %v: skipped %q, problem %q", e.Key, write, one.Skipped, one.Problem)
			}
			if (one.Ref != "") != (write && e.Want.Issue != nil) {
				t.Errorf("%s, writing %v: ref %q", e.Key, write, one.Ref)
			}
			body := one.Issue
			if one.Ref != "" {
				body = issue(t, d, one.Ref)
			}
			if miss := missing(e.Want.Issue, plain(t, body)); miss != "" {
				t.Errorf("%s, writing %v: %s", e.Key, write, miss)
			}
		}
		if listed, _ := forms.Named(ctx, "august "); !write && len(listed) != 1 {
			t.Errorf("a dry run made forms: %v", listed)
		}
	}
	if now, _ := forms.Read(ctx, from); !reflect.DeepEqual(now, was) {
		t.Error("the old queue was changed")
	}
	if got := notes(t, d); len(got) > 0 {
		t.Errorf("notes %v", got)
	}
	again, err := d.Convert(ctx, from, old.Table, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, one := range again {
		if one.Ref != "" {
			t.Errorf("%s was carried twice", one.Key)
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
			return key + ": got " + strings.TrimSpace(jsonOf(got[key])) + ", want " + jsonOf(value)
		}
	}
	return ""
}

func jsonOf(v any) string {
	raw, _ := json.Marshal(v)
	return string(raw)
}
