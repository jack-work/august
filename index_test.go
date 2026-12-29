package august_test

import (
	"errors"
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
	issues, _ := d.Spec.Decode(b.Keys)["august_index"].(map[string]any)["issues"].(map[string]any)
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
	must(t)(d.Comment(ctx, inline, "The brush is worn."))
	if got := entry("Mill Lead", inline); got["comments"] != 1.0 {
		t.Errorf("a comment is not seen in the index: %v", got)
	}
	must(t)(d.Review(ctx, inline, "commit", "mill/stones 1111111", ""))
	if got := entry("Mill Lead", inline); got["state"] != "review" || got["holder"] == nil || got["offered"].(map[string]any)["value"] != "mill/stones 1111111" {
		t.Errorf("in review: %v", got)
	}
	must(t)(d.SendBack(ctx, inline, ""))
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
