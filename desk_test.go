package august_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jack-work/figaro/api/form"

	"github.com/jack-work/august"
	"github.com/jack-work/august/internal/fake"
	"github.com/jack-work/august/internal/figaro"
)

var ctx = context.Background()

func open(t *testing.T) (*august.Desk, *fake.Forms, string) {
	t.Helper()
	s, err := august.Load()
	if err != nil {
		t.Fatal(err)
	}
	now := func() time.Time { return time.Date(2026, 1, 5, 12, 0, 0, 0, time.UTC) }
	forms := fake.New(now)
	forms.By = august.Caller{Figaro: strings.Repeat("a", 32)}
	for i, name := range []string{"Mill Lead", "Mill Reader"} {
		p := august.Post{Role: august.Role{Form: roleForm(i + 1), Name: name}, Holder: strings.Repeat(string("ab"[i]), 32)}
		forms.Held = append(forms.Held, p)
		if err := forms.Put(p.Form, map[string]any{"name": name, "target-aria": p.Holder}); err != nil {
			t.Fatal(err)
		}
	}
	n := 0
	d := &august.Desk{Spec: s, Forms: forms, Now: now, NewID: func() string { n++; return fmt.Sprintf("%012x", n) }}
	return d, forms, must(t)(d.New(ctx, august.Order{Title: "The wheel stops", Text: "Done when it turns."}))
}

func roleForm(n int) string { return fmt.Sprintf("@%030xff", n) }

func must(t *testing.T) func(string, error) string {
	return func(ref string, err error) string {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return ref
	}
}

func issue(t *testing.T, d *august.Desk, ref string) map[string]any {
	t.Helper()
	v, err := d.Show(ctx, ref)
	if err != nil {
		t.Fatal(err)
	}
	return v.Issue
}

// A figaro form merges an object that is set over another. The control writes
// that way and the claim comes back; it must be seen, not reported as done.
func TestWhatAnActionTakesAwayStaysAway(t *testing.T) {
	merging := func(_, after map[string]any) (form.Patch, error) { return figaro.Patch(nil, after) }
	done := august.Closing{Result: "done", Proof: "log", Value: "mill/wheel.log"}
	for _, c := range []struct {
		name, field string
		before      func(*august.Desk, string) (string, error)
		act         func(*august.Desk, string) (string, error)
	}{
		{"give up", "claim",
			func(d *august.Desk, ref string) (string, error) { return d.Claim(ctx, ref, 0) },
			func(d *august.Desk, ref string) (string, error) { return d.GiveUp(ctx, ref, "") }},
		{"close", "claim",
			func(d *august.Desk, ref string) (string, error) { return d.Claim(ctx, ref, 0) },
			func(d *august.Desk, ref string) (string, error) { return d.Close(ctx, ref, done) }},
		{"reopen", "close",
			func(d *august.Desk, ref string) (string, error) {
				if _, err := d.Claim(ctx, ref, 0); err != nil {
					return "", err
				}
				return d.Close(ctx, ref, done)
			},
			func(d *august.Desk, ref string) (string, error) { return d.Reopen(ctx, ref, "It stopped again.") }},
		{"edit", "not_before",
			func(d *august.Desk, ref string) (string, error) {
				return d.Edit(ctx, ref, august.Edit{Fields: map[string]any{"not_before": "2026-01-06T08:00:00Z"}})
			},
			func(d *august.Desk, ref string) (string, error) {
				return d.Edit(ctx, ref, august.Edit{Remove: []string{"not_before"}})
			}},
	} {
		for _, merges := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, merging %v", c.name, merges), func(t *testing.T) {
				d, forms, ref := open(t)
				must(t)(c.before(d, ref))
				if issue(t, d, ref)[c.field] == nil {
					t.Fatalf("no %s to take away", c.field)
				}
				if merges {
					forms.Patch = merging
				}
				_, err := c.act(d, ref)
				left := issue(t, d, ref)[c.field]
				if !merges && (err != nil || left != nil) {
					t.Errorf("left %v, err %v; want it gone", left, err)
				}
				if merges && (err == nil || left == nil) {
					t.Errorf("left %v, err %v; want the control to fail and to be reported", left, err)
				}
			})
		}
	}
}

func TestTwoWhoWriteAtOnceLoseNothing(t *testing.T) {
	d, forms, ref := open(t)
	form, _, _ := strings.Cut(ref, "#")
	times := 0
	forms.Meanwhile = func(f *fake.Forms) error {
		if times++; times > 1 {
			return nil
		}
		keep := f.Meanwhile
		f.Meanwhile = nil
		defer func() { f.Meanwhile = keep }()
		_, err := d.Comment(ctx, form, "The other was faster.")
		return err
	}
	must(t)(d.Claim(ctx, ref, 0))
	got := issue(t, d, ref)
	if got["state"] != "claimed" || len(got["comments"].(map[string]any)) != 1 {
		t.Errorf("got %v, want the claim and the other's comment", got)
	}
}

func TestOneWhoIsAlwaysLateIsTold(t *testing.T) {
	d, forms, ref := open(t)
	form, _, _ := strings.Cut(ref, "#")
	n := 0
	forms.Meanwhile = func(f *fake.Forms) error {
		b, err := f.Read(ctx, form)
		if err != nil {
			return err
		}
		n++
		keys := map[string]any{"name": b.Keys["name"], "august": b.Keys["august"], "noise": n}
		return f.Put(form, keys)
	}
	_, err := d.Claim(ctx, ref, 0)
	if !errors.Is(err, august.ErrMoved) || n < 2 {
		t.Errorf("after %d tries: %v, want ErrMoved after several", n, err)
	}
	if got := issue(t, d, ref); got["state"] != "new" {
		t.Errorf("state %v, want new", got["state"])
	}
}

func TestARetryUsesTheFormItHasMade(t *testing.T) {
	d, forms, ref := open(t)
	form, _, _ := strings.Cut(ref, "#")
	once := true
	forms.Meanwhile = func(f *fake.Forms) error {
		if !once {
			return nil
		}
		once = false
		b, err := f.Read(ctx, form)
		if err != nil {
			return err
		}
		return f.Put(form, map[string]any{"name": b.Keys["name"], "august": b.Keys["august"], "noise": 1})
	}
	must(t)(d.New(ctx, august.Order{Parent: ref, Title: "Mend the sieve", Text: "Done when tight.", Own: true}))
	if all, _ := forms.Named(ctx, "august "); len(all) != 2 {
		t.Errorf("%d issues on forms, want the parent and one child", len(all))
	}
}

func TestAStopBetweenTwoWritesIsFoundAndHealed(t *testing.T) {
	for _, moves := range []bool{false, true} {
		t.Run(fmt.Sprintf("moving out %v", moves), func(t *testing.T) {
			d, forms, parent := open(t)
			stop := errors.New("the power went")
			act := func() (string, error) {
				return d.New(ctx, august.Order{Parent: parent, Title: "Mend the sieve", Text: "Done when tight.", Own: true})
			}
			if moves {
				item := must(t)(d.New(ctx, august.Order{Parent: parent, Title: "Mend the sieve", Text: "Done when tight."}))
				act = func() (string, error) { return d.MoveOut(ctx, item) }
			}
			forms.Meanwhile = func(*fake.Forms) error { return stop }
			_, err := act()
			all, _ := forms.Named(ctx, "august ")
			if !errors.Is(err, stop) || len(all) != 2 || !strings.Contains(err.Error(), all[1].Form) {
				t.Fatalf("forms %v, err %v; want the new form named", all, err)
			}
			forms.Meanwhile = nil
			if got := rules(t, d); !slices.Contains(got, "lost_link") {
				t.Errorf("breaks %v, want lost_link", got)
			}
			must(t)(d.Repair(ctx, all[1].Form))
			if got := rules(t, d); len(got) > 0 {
				t.Errorf("breaks %v after the repair", got)
			}
			must(t)(d.Repair(ctx, all[1].Form))
		})
	}
}

func TestAWritePastTheCommandIsNamed(t *testing.T) {
	d, forms, ref := open(t)
	must(t)(d.Claim(ctx, ref, 0))
	if got := rules(t, d); len(got) > 0 {
		t.Fatalf("breaks %v before it", got)
	}
	form, _, _ := strings.Cut(ref, "#")
	b, err := forms.Read(ctx, form)
	if err != nil {
		t.Fatal(err)
	}
	b.Keys["august"].(map[string]any)["title"] = "Another title"
	forms.By = august.Caller{Figaro: strings.Repeat("e", 32)}
	if err := forms.Put(form, b.Keys); err != nil {
		t.Fatal(err)
	}
	if got := rules(t, d); !slices.Equal(got, []string{"fixed_field"}) {
		t.Errorf("breaks %v, want fixed_field", got)
	}
}

func TestABrokenIssueCanStillBeWritten(t *testing.T) {
	d, forms, ref := open(t)
	form, _, _ := strings.Cut(ref, "#")
	b, err := forms.Read(ctx, form)
	if err != nil {
		t.Fatal(err)
	}
	b.Keys["august"].(map[string]any)["next_action"] = "grease"
	if err := forms.Put(form, b.Keys); err != nil {
		t.Fatal(err)
	}
	must(t)(d.Comment(ctx, ref, "Who wrote next_action?"))
}

func TestABlockingChildIsAsUrgentAsItsParent(t *testing.T) {
	d, _, ref := open(t)
	must(t)(d.Edit(ctx, ref, august.Edit{Fields: map[string]any{"priority": "now"}}))
	blocking := must(t)(d.New(ctx, august.Order{Parent: ref, Title: "Clean", Text: "Bare.", Priority: "later"}))
	beside := must(t)(d.New(ctx, august.Order{Parent: ref, Title: "Paint", Text: "Red.", Priority: "later", Beside: true}))
	l, err := d.List(ctx, august.Filter{Standing: "open"})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, v := range l.Issues {
		got[v.Ref] = v.Urgency
	}
	if got[blocking] != "now" || got[beside] != "later" || l.Issues[2].Ref != beside {
		t.Errorf("urgency %v, last %s", got, l.Issues[2].Ref)
	}
}

func rules(t *testing.T, d *august.Desk) []string {
	t.Helper()
	r, err := d.Validate(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, b := range r.Breaks {
		out = append(out, b.Rule)
	}
	for _, u := range r.Unread {
		out = append(out, "unread "+u)
	}
	return out
}

func moveOutThatStops(t *testing.T) (d *august.Desk, forms *fake.Forms, item, left string) {
	t.Helper()
	d, forms, parent := open(t)
	if _, err := d.Index(ctx, "Mill Lead", august.Make); err != nil {
		t.Fatal(err)
	}
	item = must(t)(d.New(ctx, august.Order{Parent: parent, Title: "Mend the sieve", Text: "Done when tight."}))
	stop := errors.New("the power went")
	forms.Meanwhile = func(*fake.Forms) error { return stop }
	if _, err := d.MoveOut(ctx, item); !errors.Is(err, stop) {
		t.Fatal(err)
	}
	forms.Meanwhile = nil
	all, _ := forms.Named(ctx, "august ")
	return d, forms, item, all[len(all)-1].Form
}

func TestARepairLosesNothingThatWentOn(t *testing.T) {
	d, _, item, left := moveOutThatStops(t)
	must(t)(d.Claim(ctx, item, 0))
	must(t)(d.Close(ctx, item, august.Closing{Result: "done", Proof: "log", Value: "mill/sieve.log", Comment: "Tight now."}))
	_, err := d.Repair(ctx, left)
	got := issue(t, d, item)
	if got["state"] != "closed" || got["comments"] == nil {
		t.Fatalf("the item is %v after the repair (%v), want it closed as it was", got["state"], err)
	}
}

func TestAPointerOverAnItemThatWentOnIsNamed(t *testing.T) {
	d, forms, item, left := moveOutThatStops(t)
	must(t)(d.Comment(ctx, item, "It has two holes."))
	form, id, _ := strings.Cut(item, "#")
	b, err := forms.Read(ctx, form)
	if err != nil {
		t.Fatal(err)
	}
	b.Keys["august"].(map[string]any)["children"].(map[string]any)[id] = map[string]any{"form": left}
	if err := forms.Put(form, b.Keys); err != nil {
		t.Fatal(err)
	}
	if got := rules(t, d); !slices.Contains(got, "erased") {
		t.Errorf("breaks %v, want erased", got)
	}
}

func TestOneIssueCarriesOneClaim(t *testing.T) {
	d, forms, item, left := moveOutThatStops(t)
	must(t)(d.Claim(ctx, item, 0))
	forms.By.Figaro = strings.Repeat("c", 32)
	if _, err := d.Claim(ctx, left, 0); err == nil {
		t.Error("the copy took a second claim")
	}
	if _, err := d.Comment(ctx, left, "Mine."); err == nil {
		t.Error("the copy took a comment")
	}
}

func TestACopyIsRetired(t *testing.T) {
	for _, stops := range []bool{true, false} {
		t.Run(fmt.Sprintf("by a stop %v", stops), func(t *testing.T) {
			d, forms, item, left := moveOutThatStops(t)
			if stops {
				must(t)(d.Comment(ctx, item, "It has two holes."))
				must(t)(d.Repair(ctx, left))
			} else {
				must(t)(d.Repair(ctx, left))
				item = must(t)(d.New(ctx, august.Order{Parent: strings.SplitN(item, "#", 2)[0], Title: "Oil the gate", Text: "Done when quiet."}))
				once := true
				forms.Meanwhile = func(f *fake.Forms) error {
					if !once {
						return nil
					}
					once = false
					_, err := d.Comment(ctx, item, "It squeaks.")
					return err
				}
				must(t)(d.MoveOut(ctx, item))
				forms.Meanwhile = nil
			}
			if got := issue(t, d, item)["comments"]; got == nil {
				t.Error("the comment is lost")
			}
			if got := rules(t, d); len(got) > 0 {
				t.Errorf("breaks %v, want none once the copy is retired", got)
			}
			ref, id, _ := strings.Cut(item, "#")
			if v, err := d.Show(ctx, item); err != nil {
				t.Fatal(err)
			} else {
				ref, _, _ = strings.Cut(v.Ref, "#")
			}
			for _, backwards := range []bool{false, true} {
				forms.Backwards = backwards
				entry, _ := indexOf(t, d, "Mill Lead")[id].(map[string]any)
				if entry["state"] != "new" || entry["form"] != ref {
					t.Errorf("backwards %v: the index says %v, want the live issue on %s", backwards, entry, ref)
				}
				if got := notes(t, d); len(got) > 0 {
					t.Errorf("backwards %v: notes %v", backwards, got)
				}
				if _, err := d.Index(ctx, "Mill Lead", august.Rebuild); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

func TestALinkedChildStandsInTheIndex(t *testing.T) {
	d, _, item, left := moveOutThatStops(t)
	must(t)(d.Repair(ctx, left))
	_, id, _ := strings.Cut(item, "#")
	if entry, _ := indexOf(t, d, "Mill Lead")[id].(map[string]any); entry["form"] != left {
		t.Errorf("the index says %v, want the item on %s", entry, left)
	}
}

func TestWhatDoesNotReadIsNotTakenForClosed(t *testing.T) {
	d, forms, ref := open(t)
	const lost = "@0000000000000000000000000000dead"
	form, _, _ := strings.Cut(ref, "#")
	put := func(field string, value any) {
		t.Helper()
		b, err := forms.Read(ctx, form)
		if err != nil {
			t.Fatal(err)
		}
		b.Keys["august"].(map[string]any)[field] = value
		if err := forms.Put(form, b.Keys); err != nil {
			t.Fatal(err)
		}
	}
	refused := func(err error, rule string) {
		t.Helper()
		if err == nil || !strings.Contains(err.Error(), rule) || !strings.Contains(err.Error(), lost) {
			t.Errorf("got %v, want %s with the form that is gone", err, rule)
		}
	}
	put("after", []any{lost + "#0000000000d1"})
	_, err := d.Claim(ctx, ref, 0)
	refused(err, "must_wait")
	put("after", []any{})
	must(t)(d.Claim(ctx, ref, 0))
	put("children", map[string]any{"0000000000d2": map[string]any{"form": lost}})
	done := august.Closing{Result: "done", Proof: "log", Value: "mill/wheel.log"}
	_, err = d.Close(ctx, ref, done)
	refused(err, "open_child")
	if _, err := d.Close(ctx, ref, august.Closing{Result: "obsolete", Proof: "reason", Value: "The mill is sold."}); err != nil {
		t.Errorf("nobody can end it: %v", err)
	}
}
