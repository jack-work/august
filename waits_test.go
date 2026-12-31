package august_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jack-work/august"
	"github.com/jack-work/august/internal/fake"
)

const chat = "cccccccccccccccccccccccccccccccc"

type asking struct {
	d     *august.Desk
	forms *fake.Forms
	now   time.Time
	f     *august.Follower
}

func ask(t *testing.T) *asking {
	t.Helper()
	d, forms, _ := open(t)
	a := &asking{d: d, forms: forms, now: time.Date(2026, 1, 5, 12, 0, 0, 0, time.UTC)}
	d.Now = func() time.Time { return a.now }
	forms.Now = d.Now
	forms.Figaros = map[string]string{chat: "Paint the mill", strings.Repeat("a", 32): "lead", strings.Repeat("b", 32): "reader"}
	return a
}

func (a *asking) as(figaro string) *asking {
	a.forms.By = august.Caller{Figaro: figaro}
	if len(figaro) != 32 {
		a.forms.By = august.Caller{Person: figaro}
	}
	return a
}

func (a *asking) question(t *testing.T, title string) string {
	t.Helper()
	return must(t)(a.d.New(ctx, august.Order{Type: "question", Answerer: "baker", Title: title, Text: "Say it."}))
}

func (a *asking) answer(t *testing.T, ref, words string) {
	t.Helper()
	must(t)(a.d.Close(ctx, ref, august.Closing{Result: "done", Proof: "answer", Value: words, Where: "At the mill"}))
}

func (a *asking) tick(t *testing.T, after time.Duration) []august.Delivery {
	t.Helper()
	a.now = a.now.Add(after)
	by := a.forms.By
	a.forms.By = august.Caller{Person: "service"}
	defer func() { a.forms.By = by }()
	_, told, err := a.f.Tick(ctx, func(context.Context) error { return nil })
	if err != nil && !a.forms.Deaf {
		t.Fatal(err)
	}
	return told
}

func (a *asking) list(t *testing.T) {
	t.Helper()
	if _, err := a.d.MakeWaits(ctx, "baker", "Mill Reader"); err != nil {
		t.Fatal(err)
	}
	a.f = a.d.Follower(true)
}

func TestWhatWasAnsweredBeforeTheListIsNotTold(t *testing.T) {
	a := ask(t)
	old := a.question(t, "Old?")
	a.as("baker").answer(t, old, "Yes.")
	a.now = a.now.Add(time.Hour)
	a.as(strings.Repeat("a", 32)).list(t)
	open := a.question(t, "New?")
	for range 5 {
		if told := a.tick(t, 2*time.Minute); len(told)+len(a.forms.Said) != 0 {
			t.Fatalf("told %v, said %v", told, a.forms.Said)
		}
	}
	a.as("baker").answer(t, open, "No.")
	a.tick(t, time.Second)
	if len(a.forms.Said) != 0 {
		t.Errorf("told in the first minute, that is left to whoever took the answer: %v", a.forms.Said)
	}
	a.tick(t, 2*time.Minute)
	a.tick(t, 2*time.Minute)
	a.f = a.d.Follower(true)
	a.tick(t, 2*time.Minute)
	if len(a.forms.Said) != 1 || !strings.Contains(a.forms.Said[0], `"New?": answered by baker, At the mill: "No."`) {
		t.Errorf("said %v, want the new answer once", a.forms.Said)
	}
}

func TestTheAnswerWaitsForSomebody(t *testing.T) {
	a := ask(t)
	a.list(t)
	ref := a.as(chat).question(t, "Which colour?")
	a.as("baker").answer(t, ref, "Red.")
	name := a.forms.Figaros[chat]
	delete(a.forms.Figaros, chat)
	one, err := a.d.Deliver(ctx, ref)
	if err != nil || one.Told || !strings.Contains(one.Why, "waits") {
		t.Errorf("%+v, %v, want it to wait", one, err)
	}
	if told := a.tick(t, 2*time.Minute); len(told) != 0 {
		t.Errorf("told %v and nobody is there", told)
	}
	a.forms.Figaros[chat] = name
	a.forms.Deaf = true
	if _, err := a.d.Deliver(ctx, ref); err == nil {
		t.Error("a message that failed is no error")
	}
	a.forms.Deaf = false
	if one, err := a.d.Deliver(ctx, ref); err != nil || !one.Told {
		t.Errorf("%+v, %v: a message that failed holds up the next", one, err)
	}
	if told := a.tick(t, 2*time.Minute); len(told) != 0 || len(a.forms.Said) != 1 || !strings.HasPrefix(a.forms.Said[0], chat) {
		t.Errorf("told %v, said %v, want the chat once", told, a.forms.Said)
	}
}

func TestTodaysHolderHearsItAndEachEndOnce(t *testing.T) {
	a := ask(t)
	a.list(t)
	ref := a.question(t, "Sell it?")
	a.forms.Held[0].Holder = chat
	a.as("baker").answer(t, ref, "No.")
	for range 2 {
		if one, err := a.d.Deliver(ctx, ref); err != nil || !one.Told || one.To != chat {
			t.Errorf("%+v, %v", one, err)
		}
	}
	must(t)(a.as(chat).d.Reopen(ctx, ref, "The buyer pays more."))
	a.as("baker").answer(t, ref, "Yes.")
	a.tick(t, 2*time.Minute)
	if len(a.forms.Said) != 2 || !strings.Contains(a.forms.Said[1], `"Yes."`) {
		t.Errorf("said %v, want each answer once", a.forms.Said)
	}
	must(t)(a.as(chat).d.Reopen(ctx, ref, "Once more."))
	a.answer(t, ref, "He said yes in the chat.")
	if told := a.tick(t, 2*time.Minute); len(told) != 1 || len(a.forms.Said) != 2 {
		t.Errorf("told %v, said %v: who wrote it down knows it", told, a.forms.Said)
	}
}

func TestTwoWhoTellAtOnceTellOnce(t *testing.T) {
	a := ask(t)
	a.list(t)
	ref := a.question(t, "Sell it?")
	a.as("baker").answer(t, ref, "No.")
	busy := false
	a.forms.Meanwhile = func(*fake.Forms) error {
		if busy {
			return nil
		}
		busy = true
		_, err := a.d.Deliver(ctx, ref)
		return err
	}
	if _, err := a.d.Deliver(ctx, ref); err != nil {
		t.Fatal(err)
	}
	if len(a.forms.Said) != 1 {
		t.Errorf("said %v", a.forms.Said)
	}
}

func TestAnItemTakesWhatStandsBesideItAlong(t *testing.T) {
	a := ask(t)
	a.list(t)
	root := a.as(chat).question(t, "Which colour?")
	item := must(t)(a.d.New(ctx, august.Order{Parent: root, Title: "Buy it", Text: "One pot.", About: chat}))
	own := must(t)(a.d.MoveOut(ctx, item))
	form, id, _ := strings.Cut(own, "#")
	b, err := a.forms.Read(ctx, form)
	if err != nil {
		t.Fatal(err)
	}
	beside, _ := b.Keys["august_more"].(map[string]any)[id].(map[string]any)
	owner, _ := beside["owner"].(map[string]any)
	if beside["about"] != chat || owner["figaro"] != chat || owner["name"] != "Paint the mill" {
		t.Errorf("beside it stands %v", beside)
	}
	if up, err := a.forms.Read(ctx, root); err == nil && up.Keys["august_more"].(map[string]any)[id] != nil {
		t.Error("it stands beside the parent too")
	}
	if r, err := a.d.Validate(ctx, nil); err != nil || len(r.Breaks)+len(r.Notes) > 1 {
		t.Errorf("%v %v", r, err)
	}
}

func TestAMarkThatFailsOnceIsWrittenAgain(t *testing.T) {
	a := ask(t)
	a.list(t)
	ref := a.question(t, "Sell it?")
	a.as("baker").answer(t, ref, "No.")
	writes := 0
	a.forms.Meanwhile = func(*fake.Forms) error {
		if writes++; writes == 2 {
			return errors.New("the disk is slow")
		}
		return nil
	}
	if one, err := a.d.Deliver(ctx, ref); err != nil || !one.Told {
		t.Errorf("%+v, %v", one, err)
	}
	for range 3 {
		a.tick(t, 3*time.Minute)
	}
	if len(a.forms.Said) != 1 {
		t.Errorf("said %v", a.forms.Said)
	}
}

func TestWhoIsAwayIsLookedForOnceAMinute(t *testing.T) {
	a := ask(t)
	a.list(t)
	if _, err := a.d.MakeWaits(ctx, "miller", "Mill Reader"); err != nil {
		t.Fatal(err)
	}
	ref := a.as(chat).question(t, "Which colour?")
	a.as("baker").answer(t, ref, "Red.")
	a.forms.Deaf, a.forms.Asked = true, 0
	a.tick(t, 2*time.Minute)
	for range 9 {
		a.tick(t, 5*time.Second)
	}
	if a.forms.Asked != 1 {
		t.Errorf("tried %d times in a minute", a.forms.Asked)
	}
}
