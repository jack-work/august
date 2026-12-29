package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jack-work/figaro/api/transport"
	"github.com/jack-work/figaro/sdk"

	"github.com/jack-work/august"
	"github.com/jack-work/august/internal/figaro"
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
		"config/config.toml":            "default_outfit = \"scratch\"\ninteractive = false\n",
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
