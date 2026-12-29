package august_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/jack-work/august"
	"github.com/jack-work/august/internal/fake"
)

func hanging(t *testing.T, d *august.Desk, parent string) []string {
	t.Helper()
	v, err := d.Show(ctx, parent)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, child := range v.Children {
		out = append(out, child.Ref)
	}
	return out
}

func TestAMoveThatStopsIsFinishedByTheSameCommand(t *testing.T) {
	for stop := 1; stop <= 7; stop++ {
		d, forms, from := open(t)
		for _, owner := range []string{"Mill Lead", "Mill Reader"} {
			if _, err := d.Index(ctx, owner, august.Make); err != nil {
				t.Fatal(err)
			}
		}
		to := must(t)(d.New(ctx, august.Order{Title: "Winter work", Text: "All of it.", Owner: "Mill Reader"}))
		item := must(t)(d.New(ctx, august.Order{Parent: from, Title: "Clean", Text: "Bare.", Own: true}))
		writes := 0
		forms.Meanwhile = func(*fake.Forms) error {
			if writes++; writes == stop {
				return errors.New("the power went")
			}
			return nil
		}
		_, stopped := d.Move(ctx, item, to)
		forms.Meanwhile = nil
		if stop <= 3 && stopped == nil {
			t.Fatalf("write %d did not stop the move", stop)
		}
		if v, err := d.Show(ctx, item); err != nil || v.Ref != item {
			t.Fatalf("stopped at write %d, the issue is lost: %v", stop, err)
		}
		if got := append(hanging(t, d, from), hanging(t, d, to)...); !slices.Contains(got, item) {
			t.Errorf("stopped at write %d, it hangs under nothing", stop)
		}
		m, err := d.Move(ctx, item, to)
		if err != nil {
			t.Fatalf("stopped at write %d, and again: %v", stop, err)
		}
		if stop <= 3 && (m.From != from || !m.FromIsFree) {
			t.Errorf("stopped at write %d: it came from %+v, want %s, free", stop, m, from)
		}
		if got := hanging(t, d, from); len(got) > 0 {
			t.Errorf("stopped at write %d: the old parent still has %v", stop, got)
		}
		if got := hanging(t, d, to); !slices.Equal(got, []string{item}) {
			t.Errorf("stopped at write %d: the new parent has %v", stop, got)
		}
		if _, err := d.Index(ctx, "", august.Rebuild); stop > 3 && err != nil {
			t.Fatal(err)
		}
		_, id, _ := strings.Cut(from, "#")
		if entry, _ := indexOf(t, d, "Mill Lead")[id].(map[string]any); entry == nil || entry["children"] != nil {
			t.Errorf("stopped at write %d: the index has the old parent as %v", stop, entry)
		}
		if got := notes(t, d); len(got) > 0 {
			t.Errorf("stopped at write %d: notes %v", stop, got)
		}
	}
}

func TestAMoveAndAnotherWriterBothStand(t *testing.T) {
	for at := 1; at <= 3; at++ {
		d, forms, from := open(t)
		to := must(t)(d.New(ctx, august.Order{Title: "Winter work", Text: "All of it."}))
		item := must(t)(d.New(ctx, august.Order{Parent: from, Title: "Clean", Text: "Bare.", Own: true}))
		writes := 0
		forms.Meanwhile = func(f *fake.Forms) error {
			if writes++; writes != at {
				return nil
			}
			keep := f.Meanwhile
			f.Meanwhile = nil
			defer func() { f.Meanwhile = keep }()
			for _, ref := range []string{from, to, item} {
				if _, err := d.Comment(ctx, ref, "Said meanwhile."); err != nil {
					return err
				}
			}
			return nil
		}
		if _, err := d.Move(ctx, item, to); err != nil {
			t.Fatalf("at write %d: %v", at, err)
		}
		forms.Meanwhile = nil
		for _, ref := range []string{from, to, item} {
			if said, _ := issue(t, d, ref)["comments"].(map[string]any); len(said) != 1 {
				t.Errorf("at write %d: %s has %d comments, want the one of the other", at, ref, len(said))
			}
		}
		if got := append(hanging(t, d, from), hanging(t, d, to)...); !slices.Equal(got, []string{item}) {
			t.Errorf("at write %d: it hangs at %v", at, got)
		}
		if got := notes(t, d); len(got) > 0 {
			t.Errorf("at write %d: notes %v", at, got)
		}
	}
}

func TestThereAndBackLeavesOneChild(t *testing.T) {
	d, forms, a := open(t)
	b := must(t)(d.New(ctx, august.Order{Title: "Winter work", Text: "All of it."}))
	item := must(t)(d.New(ctx, august.Order{Parent: a, Title: "Clean", Text: "Bare."}))
	_, id, _ := strings.Cut(item, "#")
	for _, to := range []string{b, a, b, a} {
		m, err := d.Move(ctx, item, to)
		if err != nil {
			t.Fatal(err)
		}
		if got := append(hanging(t, d, a), hanging(t, d, b)...); !slices.Equal(got, []string{m.Ref}) {
			t.Errorf("under %s: children %v, want %s once", to, got, m.Ref)
		}
		if v, err := d.Show(ctx, item); err != nil || v.Ref != m.Ref || !strings.HasSuffix(m.Ref, id) {
			t.Errorf("its first name leads to %s, err %v, want %s", v.Ref, err, m.Ref)
		}
	}
	forms.By = august.Caller{Figaro: strings.Repeat("b", 32)}
	if _, err := d.Move(ctx, item, b); err == nil {
		t.Error("another role moved it")
	}
	if got := notes(t, d); len(got) > 0 {
		t.Errorf("notes %v", got)
	}
}
