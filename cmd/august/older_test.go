package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/jack-work/figaro/api/aria"
	"github.com/jack-work/figaro/api/transport"
	"github.com/jack-work/figaro/sdk"

	"github.com/jack-work/august"
)

const olderBinary = "AUGUST_OLDER"

func command(a *app, args ...string) int { return run(context.Background(), a, args) }

// Every figaro may still have the August before these fields. It must go on
// with an issue that carries them, call nothing broken and drop nothing.
func TestAnOlderAugustGoesOnOnAFigaro(t *testing.T) {
	older := os.Getenv(olderBinary)
	if older == "" {
		t.Skip(olderBinary + " names no august")
	}
	h := liveFigaro(t)
	ctx := context.Background()
	s, err := august.Load()
	if err != nil {
		t.Fatal(err)
	}
	h.seat(t, "Mill Lead", "lead")
	h.seat(t, "Mill Reader", "reader")
	as := func(player string) *august.Desk {
		_, forms := h.enter(t, player)
		return &august.Desk{Spec: s, Forms: forms(player), Now: time.Now, NewID: august.RandomID}
	}
	check := func(what string, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
	}
	run := func(player string, args ...string) string {
		t.Helper()
		id, _ := h.enter(t, player)
		c := exec.Command(older, args...)
		c.Env = append(os.Environ(), "AUGUST_FIGARO="+h.socket, "FIGARO_ARIA="+id, "USER="+player)
		out, err := c.CombinedOutput()
		if err != nil || strings.Contains(string(out), "broken") || strings.Contains(string(out), "note:") {
			t.Fatalf("the older august %q: %v\n%s", args, err, out)
		}
		return string(out)
	}
	_, err = as("lead").Index(ctx, "Mill Reader", august.Make)
	check("index", err)
	_, err = as("lead").MakeWaits(ctx, "baker", "Mill Reader")
	check("list", err)
	lane := h.seats["player lane"]
	root, err := as("lane").New(ctx, august.Order{Title: "Paint the mill", Text: "All of it.", About: lane, Short: "Paint it"})
	check("new", err)
	item, err := as("lane").New(ctx, august.Order{Parent: root, Type: "question", Answerer: "baker", Title: "Which colour?", Text: "One.", About: root, Beside: true})
	check("child", err)

	run("lead", "list")
	run("lead", "show", root)
	run("lane", "claim", root)
	run("lead", "comment", item, "--text", "Said by the older one.")
	run("lane", "give-up", root)
	run("lane", "edit", root, "--priority", "now")
	run("lane", "move-out", item)
	run("lead", "index")
	run("lead", "validate")
	run("baker", "answer", item, "--words", "Red.", "--where", "At the mill")
	run("lead", "list", "--state", "all", "--json")

	v, err := as("lead").Show(ctx, item)
	check("show", err)
	owner, _ := v.Beside["owner"].(map[string]any)
	if v.Beside["about"] != root || owner["figaro"] != lane || v.Issue["state"] != "closed" {
		t.Errorf("after the older one: %v beside %v", v.Issue["state"], v.Beside)
	}
	for _, want := range []string{"", "it was told before"} {
		one, err := as("baker").Deliver(ctx, item)
		if err != nil || !one.Told || one.To != lane || one.Why != want {
			t.Errorf("%+v, %v", one, err)
		}
	}
	a, err := sdk.DialAria(sdk.Addr{Endpoint: transport.UnixEndpoint(h.socket), ID: lane}, nil)
	check("dial", err)
	defer a.Close()
	var heard string
	if !eventually(func() bool {
		page, err := a.Read(ctx, aria.Anchor{}, 1<<20)
		raw, _ := json.Marshal(page)
		heard = string(raw)
		return err == nil && strings.Contains(heard, "Red.")
	}) {
		t.Errorf("it heard %.600s", heard)
	}
	if n := strings.Count(heard, "answered by baker"); n != 1 {
		t.Errorf("it heard it %d times", n)
	}
	run("lead", "validate")
	run("lead", "index")

	_, id, _ := strings.Cut(root, "#")
	short := root[:9] + "#" + id
	lead, _ := h.enter(t, "lead")
	c := exec.Command(older, "comment", short, "--text", "Called by a short name.")
	c.Env = append(os.Environ(), "AUGUST_FIGARO="+h.socket, "FIGARO_ARIA="+lead)
	said, _ := c.CombinedOutput()
	mend := as("lead").Follower(false)
	_, _, err = mend.Tick(ctx, func(context.Context) error { return nil })
	check("tick", err)
	var out bytes.Buffer
	player, forms := h.enter(t, "lead")
	if code := command(&app{forms: forms, figaro: player, now: time.Now, newID: august.RandomID, in: strings.NewReader(""), out: &out, err: &out}, "comment", short, "--text", "Once more."); code != 0 || !strings.Contains(out.String(), root) {
		t.Errorf("a short name: exit %d, %s", code, &out)
	}
	l, err := as("lead").List(ctx, august.Filter{Standing: "all"})
	if err != nil || len(l.Issues) != 2 {
		t.Errorf("%d issues are listed, %v; the older one said %s", len(l.Issues), err, said)
	}
	r, err := as("lead").Validate(ctx, nil)
	if err != nil || len(r.Breaks)+len(r.Notes)+len(r.Unread) > 0 {
		t.Errorf("%+v %v", r, err)
	}
}
