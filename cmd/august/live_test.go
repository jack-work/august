package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jack-work/figaro/api/rpc"
	"github.com/jack-work/figaro/api/transport"
	"github.com/jack-work/figaro/sdk"

	"github.com/jack-work/august"
	"github.com/jack-work/august/internal/figaro"
	client "github.com/jack-work/august/sdk"
)

const liveBinary = "AUGUST_LIVE_FIGARO"

type liveHouse struct {
	socket string
	seats  map[string]string
}

// The daemon is a throwaway one in a directory of its own. The tests start
// only behind the wall, where the figaro of the machine cannot be reached.
func liveFigaro(t *testing.T) *liveHouse {
	t.Helper()
	binary := os.Getenv(liveBinary)
	if binary == "" {
		t.Skip(liveBinary + " names no figaro")
	}
	if _, err := os.Lstat("/run/user"); err == nil {
		t.Fatal("this is not behind the wall")
	}
	return startFigaro(t, binary)
}

func TestScriptsOnAFigaro(t *testing.T) {
	h := liveFigaro(t)
	play(t, func(func() time.Time) house { return h })
}

// The control sets the whole issue over the old one, as figaro set does: the
// claim must still be there, or this row proves nothing about the command.
func TestAClaimTakenAwayOnAFigaro(t *testing.T) {
	h := liveFigaro(t)
	ctx := context.Background()
	f := &figaro.Forms{Socket: h.socket}
	claimed := map[string]any{"august": map[string]any{"state": "claimed", "claim": map[string]any{"until": "noon"}}}
	given := map[string]any{"august": map[string]any{"state": "new"}}
	for _, merges := range []bool{false, true} {
		form, err := f.Mint(ctx, claimed)
		if err != nil {
			t.Fatal(err)
		}
		board, err := f.Read(ctx, form)
		if err != nil {
			t.Fatal(err)
		}
		if merges {
			board.Keys = nil
		}
		if err := f.Write(ctx, form, board, given); err != nil {
			t.Fatal(err)
		}
		after, err := f.Read(ctx, form)
		if err != nil {
			t.Fatal(err)
		}
		issue := after.Keys["august"].(map[string]any)
		if issue["state"] != "new" || (issue["claim"] != nil) != merges {
			t.Errorf("merging %v: %v", merges, issue)
		}
		late := map[string]any{"august": map[string]any{"state": "closed"}}
		if err := f.Write(ctx, form, board, late); !errors.Is(err, august.ErrMoved) {
			t.Errorf("a write under an old version: %v, want ErrMoved", err)
		}
	}
}

// Lanes make issues and are reaped. The issue, its child and its long text
// must read and take a write from another when their maker is gone.
func TestAnIssueOutlivesItsMakerOnAFigaro(t *testing.T) {
	h := liveFigaro(t)
	ctx := context.Background()
	s, err := august.Load()
	if err != nil {
		t.Fatal(err)
	}
	lead := h.seat(t, "Mill Lead", "lead")
	a, err := sdk.DialAngelus(transport.UnixEndpoint(h.socket))
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	long := strings.Repeat("The wheel stops at low water. ", 60)
	for _, end := range []string{"reaped", "killed"} {
		t.Run(end, func(t *testing.T) {
			var life *rpc.FormPatch
			if end == "reaped" {
				ttl, err := figaro.Patch(nil, map[string]any{"system": map[string]any{"ttl": "3s"}})
				if err != nil {
					t.Fatal(err)
				}
				life = &ttl
			}
			maker, err := a.FormBind(ctx, "null", []string{"scratch"}, life)
			if err != nil {
				t.Fatal(err)
			}
			as := func(player string) *august.Desk {
				h.seats["player maker"] = maker.FigaroID
				_, forms := h.enter(t, player)
				return &august.Desk{Spec: s, Forms: forms(""), Now: time.Now, NewID: august.RandomID}
			}
			root, err := as("maker").New(ctx, august.Order{Owner: lead, Title: "The wheel stops", Text: long})
			if err != nil {
				t.Fatal(err)
			}
			child, err := as("maker").New(ctx, august.Order{Parent: root, Title: "Clean the stones", Text: "Done when bare.", Own: true})
			if err != nil {
				t.Fatal(err)
			}
			if end == "killed" {
				if _, err := a.Kill(ctx, rpc.KillRequest{FigaroID: maker.FigaroID, Recursive: true, Now: true}); err != nil {
					t.Fatal(err)
				}
			}
			if !eventually(func() bool { return isGone(t, a, maker.FigaroID) }) {
				l, _ := a.List(ctx)
				for _, row := range l.Figaros {
					if row.ID == maker.FigaroID {
						t.Logf("held by %q: %s; ttl %d ms, reaps at %d, now %d", row.HeldBy, row.HeldWhy, row.TTLMS, row.ReapsAt, time.Now().UnixMilli())
					}
				}
				t.Fatalf("the maker is not %s after 30 s, so this shows nothing", end)
			}
			r, err := as("reader").Validate(ctx, []string{root, child})
			if err != nil || len(r.Breaks)+len(r.Unread) > 0 {
				t.Errorf("breaks %v, unread %v, err %v", r.Breaks, r.Unread, err)
			}
			v, err := as("reader").Show(ctx, root)
			if err != nil || len(v.Children) != 1 || len(v.Texts) != 1 {
				t.Fatalf("%d children, %d texts, err %v; want one of each", len(v.Children), len(v.Texts), err)
			}
			for _, said := range v.Texts {
				if said != long {
					t.Errorf("the long text reads %q", said)
				}
			}
			for _, ref := range []string{root, child} {
				if _, err := as("lead").Claim(ctx, ref, 0); err != nil {
					t.Errorf("claim %s: %v", ref, err)
				}
			}
			if _, err := as("lead").Edit(ctx, root, august.Edit{Fields: map[string]any{"priority": "now"}}); err != nil {
				t.Errorf("the owner in the place of the maker: %v", err)
			}
		})
	}
}

func isGone(t *testing.T, a *sdk.Angelus, id string) bool {
	t.Helper()
	l, err := a.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range l.Figaros {
		if row.ID == id {
			return row.ReapedAt > 0
		}
	}
	return true
}

func eventually(done func() bool) bool {
	for range 300 {
		if done() {
			return true
		}
		time.Sleep(100 * time.Millisecond)
	}
	return false
}

// Each writer has a connection of its own. A writer may be told that others
// were faster every time; what it was told is written must be there.
func TestManyWritersOnAFigaro(t *testing.T) {
	h := liveFigaro(t)
	ctx := context.Background()
	s, err := august.Load()
	if err != nil {
		t.Fatal(err)
	}
	h.seat(t, "Mill Lead", "lead")
	_, forms := h.enter(t, "lead")
	desk := func() *august.Desk {
		return &august.Desk{Spec: s, Forms: forms(""), Now: time.Now, NewID: august.RandomID}
	}
	ref, err := desk().New(ctx, august.Order{Title: "The wheel stops", Text: "Done when it turns."})
	if err != nil {
		t.Fatal(err)
	}
	const writers, each = 6, 5
	var written, late, failed atomic.Int64
	var all sync.WaitGroup
	for w := range writers {
		all.Go(func() {
			d := desk()
			for n := range each {
				switch _, err := d.Comment(ctx, ref, fmt.Sprintf("writer %d, word %d", w, n)); {
				case err == nil:
					written.Add(1)
				case errors.Is(err, august.ErrMoved):
					late.Add(1)
				default:
					failed.Add(1)
					t.Error(err)
				}
			}
		})
	}
	all.Wait()
	v, err := desk().Show(ctx, ref)
	if err != nil {
		t.Fatal(err)
	}
	kept, _ := v.Issue["comments"].(map[string]any)
	t.Logf("%d written, %d late, %d failed", written.Load(), late.Load(), failed.Load())
	if int64(len(kept)) != written.Load() || written.Load() < each {
		t.Errorf("%d comments are there, %d were written", len(kept), written.Load())
	}
}

func startFigaro(t *testing.T, binary string) *liveHouse {
	t.Helper()
	dir, err := os.MkdirTemp("", "f")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	at := func(name string) string { return filepath.Join(dir, name) }
	for _, d := range []string{"home", "xdg", "state", "run", "cache", "hush", "config/outfits", "config/providers"} {
		if err := os.MkdirAll(at(d), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for name, body := range map[string]string{
		"config/config.toml":            "default_outfit = \"scratch\"\ninteractive = false\n[memory]\nsweep_interval_seconds = 1\nkeepalive_minutes = 0\n",
		"config/providers/gateway.toml": "base_url = \"http://127.0.0.1:9/v1\"\n",
		"config/outfits/scratch.toml":   "[system]\nprovider = \"gateway\"\nmodel = \"auto\"\nmax_tokens = 64\nmax_context_tokens = 200000\n",
	} {
		if err := os.WriteFile(at(name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	log, err := os.Create(at("log"))
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(binary, "--angelus")
	cmd.Stdout, cmd.Stderr = log, log
	cmd.Env = []string{
		"PATH=/nonexistent", "HOME=" + at("home"), "XDG_RUNTIME_DIR=" + at("xdg"),
		"FIGARO_STATE_DIR=" + at("state"), "FIGARO_RUNTIME_DIR=" + at("run"), "FIGARO_CONFIG_DIR=" + at("config"),
		"FIGARO_CONFIG_BASE=", "FIGARO_CACHE_DIR=" + at("cache"), "FIGARO_HUSH_APP=figaro-august-live",
		"FIGARO_HUSH_DIR=" + at("hush"), "FIGARO_HUSH_PASSPHRASE=scratch", "FIGARO_NO_ANGELUS_SCOPE=1", "HUSH_NO_AGENT_SCOPE=1",
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cmd.Process.Kill()
		cmd.Wait()
		if t.Failed() {
			said, _ := os.ReadFile(at("log"))
			t.Logf("the daemon said:\n%.8000s", said)
		}
	})
	h := &liveHouse{socket: at("run/angelus.sock"), seats: map[string]string{}}
	for range 400 {
		if a, err := sdk.DialAngelus(transport.UnixEndpoint(h.socket)); err == nil {
			defer a.Close()
			st, err := a.Status(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("figaro %s", st.Release)
			for name := range players {
				made, err := a.Create(context.Background(), []string{"scratch"}, nil)
				if err != nil {
					t.Fatal(err)
				}
				h.seats["player "+name] = made.FigaroID
			}
			return h
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("the daemon did not open its socket within 20 s")
	return nil
}

func (h *liveHouse) seat(t *testing.T, role, player string) string {
	t.Helper()
	keys := map[string]any{"name": role, "target-aria": h.seats["player "+player]}
	if h.seats[role] == "" {
		h.seats[role] = h.mintRole(t, keys)
	} else {
		h.setRole(t, h.seats[role], keys)
	}
	return h.seats[role]
}

func (h *liveHouse) twin(t *testing.T, role, player string) {
	t.Helper()
	form := h.mintRole(t, map[string]any{"name": role, "target-aria": h.seats["player "+player]})
	t.Cleanup(func() { h.setRole(t, form, map[string]any{"name": role}) })
}

func (h *liveHouse) end(t *testing.T, role string) {
	t.Helper()
	h.setRole(t, h.seats[role], map[string]any{"name": role})
}

func (h *liveHouse) mintRole(t *testing.T, keys map[string]any) string {
	t.Helper()
	form, err := (&figaro.Forms{Socket: h.socket}).Mint(context.Background(), keys)
	if err != nil {
		t.Fatal(err)
	}
	return form
}

func (h *liveHouse) setRole(t *testing.T, form string, keys map[string]any) {
	t.Helper()
	ctx := context.Background()
	f := &figaro.Forms{Socket: h.socket}
	board, err := f.Read(ctx, form)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Write(ctx, form, board, keys); err != nil {
		t.Fatal(err)
	}
}

func (h *liveHouse) enter(t *testing.T, player string) (string, func(string) august.Forms) {
	id := h.seats["player "+player]
	t.Setenv("FIGARO_ARIA", id)
	return id, func(person string) august.Forms {
		return &figaro.Forms{Socket: h.socket, Person: person}
	}
}

func TestAStrangerSocketIsNamed(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "none.sock")
	_, err := (&figaro.Forms{Socket: missing}).Read(context.Background(), "@"+strings.Repeat("0", 32))
	if err == nil || !strings.Contains(err.Error(), missing) {
		t.Errorf("got %v, want the socket named", err)
	}
}

func TestAnOldQueueIsCarriedOverOnAFigaro(t *testing.T) {
	h := liveFigaro(t)
	ctx := context.Background()
	s, err := august.Load()
	if err != nil {
		t.Fatal(err)
	}
	h.seat(t, "Mill Lead", "lead")
	until := time.Now().Add(48 * time.Hour).UTC().Truncate(time.Second).Format(time.RFC3339)
	queue := map[string]any{
		"held": map[string]any{"title": "Mend the sieve", "owner": "Mill Lead", "state": "claimed", "detail": strings.Repeat("Done when tight. ", 100),
			"claimed_by": map[string]any{"role": "Mill Lead", "lease_until": until}},
		"waits":    map[string]any{"title": "Paint the door", "owner": "Mill Lead", "state": "blocked", "blocked_on": "miller: red or green?", "links": []any{"mill/door"}},
		"finished": map[string]any{"title": "Dig", "owner": "Mill Lead", "state": "done"},
	}
	_, open := h.enter(t, "lead")
	from, err := open("").Mint(ctx, map[string]any{"name": "old queue", "queue": queue})
	if err != nil {
		t.Fatal(err)
	}
	was, err := open("").Read(ctx, from)
	if err != nil {
		t.Fatal(err)
	}
	d := &august.Desk{Spec: s, Forms: open(""), Now: time.Now, NewID: august.RandomID}
	table := august.Table{
		Roles: map[string]string{"Mill Lead": "Mill Lead"}, People: map[string]string{"miller": "miller"},
		States:     map[string]string{"posted": "new", "blocked": "new", "claimed": "claimed", "done": "closed"},
		Priorities: map[string]string{"": "next"}, Text: []string{"detail"}, Comments: []string{"*"}, Blockers: []string{"blocked_on"},
	}
	carry := func(write bool) map[string]august.Carried {
		t.Helper()
		got := map[string]august.Carried{}
		if err := d.Convert(ctx, from, table, write, func(one august.Carried) { got[one.Key] = one }); err != nil {
			t.Fatal(err)
		}
		for key, one := range got {
			if one.Problem != "" {
				t.Fatalf("%s: %s", key, one.Problem)
			}
		}
		return got
	}
	table.Read = map[string]string{}
	for key, one := range carry(false) {
		table.Read[key] = one.Digest
	}
	first, second := carry(true), carry(true)
	for _, key := range []string{"held", "waits"} {
		if first[key].Ref == "" || second[key].Ref != first[key].Ref || !second[key].There {
			t.Fatalf("%s: first %+v, second %+v", key, first[key], second[key])
		}
	}
	held, err := d.Show(ctx, first["held"].Ref)
	if err != nil {
		t.Fatal(err)
	}
	claim, _ := held.Issue["claim"].(map[string]any)
	if held.Standing != "claimed" || claim["until"] != until || len(held.Texts) != 1 {
		t.Errorf("the held one: %s until %v, %d long texts", held.Standing, claim["until"], len(held.Texts))
	}
	waits, err := d.Show(ctx, first["waits"].Ref)
	if err != nil {
		t.Fatal(err)
	}
	if len(waits.BlockedBy) != 1 || len(waits.Children) != 1 || waits.Children[0].Issue["answerer"] != "miller" {
		t.Errorf("the one that waits: blocked by %v, children %+v", waits.BlockedBy, waits.Children)
	}
	made, err := d.Index(ctx, "Mill Lead", august.Make)
	if err != nil || len(made) != 1 || made[0].Issues != 3 {
		t.Errorf("the index: %+v, err %v; want 3 issues", made, err)
	}
	r, err := d.Validate(ctx, nil)
	if err != nil || len(r.Breaks)+len(r.Notes)+len(r.Unread) > 0 {
		t.Errorf("breaks %v, notes %v, unread %v, err %v", r.Breaks, r.Notes, r.Unread, err)
	}
	now, err := open("").Read(ctx, from)
	if err != nil || !reflect.DeepEqual(now, was) {
		t.Errorf("the old queue was changed, err %v", err)
	}
}

func TestTheGoPackageOnAFigaro(t *testing.T) {
	h := liveFigaro(t)
	ctx := context.Background()
	h.seat(t, "Mill Lead", "lead")
	c, err := client.Open(client.Options{Socket: h.socket, Person: "miller"})
	if err != nil {
		t.Fatal(err)
	}
	ref, err := c.New(ctx, client.Order{Owner: "Mill Lead", Title: "The wheel stops", Text: "Done when it turns."})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Claim(ctx, ref, time.Hour); err != nil {
		t.Fatal(err)
	}
	if l, err := c.List(ctx, client.Filter{}); err != nil || len(l.Issues) != 1 || l.Issues[0].Standing != "claimed" {
		t.Errorf("listed %+v, err %v; want the one claimed issue", l.Issues, err)
	}
	var refused *client.Refused
	if _, err := c.Close(ctx, ref, client.Closing{Result: "done", Proof: "reason", Value: "It looks fine."}); !errors.As(err, &refused) {
		t.Errorf("done without a proof: %v", err)
	}
	if _, err := c.Close(ctx, ref, client.Closing{Result: "done", Proof: "log", Value: "mill/wheel.log"}); err != nil {
		t.Fatal(err)
	}
	if v, err := c.Show(ctx, ref); err != nil || v.Standing != "closed" {
		t.Errorf("it stands %q, err %v", v.Standing, err)
	}
	if r, err := c.Validate(ctx, ref); err != nil || len(r.Breaks) > 0 || len(c.Behind()) > 0 {
		t.Errorf("breaks %v, err %v", r.Breaks, err)
	}
}
