package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jack-work/august"
	"github.com/jack-work/august/internal/fake"
)

type step struct {
	As    string
	Later string
	Seat  map[string]string
	Twin  map[string]string
	Gone  string
	Run   []string
	Hand  map[string]any
	Tick  bool
	Stdin string
	Fill  int
	Keep  string
	Exit  int
	Has   []string
	Not   []string
}

type script struct {
	Name  string
	Steps []step
}

type house interface {
	seat(t *testing.T, role, player string) string
	twin(t *testing.T, role, player string)
	end(t *testing.T, role string)
	enter(t *testing.T, player string) (figaroID string, forms func(person string) august.Forms)
}

type minting struct {
	august.Forms
	made *[]string
}

func (m minting) Mint(ctx context.Context, keys map[string]any) (string, error) {
	form, err := m.Forms.Mint(ctx, keys)
	if err == nil {
		*m.made = append(*m.made, form)
	}
	return form, err
}

func TestScriptsOnTheFake(t *testing.T) {
	play(t, func(now func() time.Time) house {
		return &fakeHouse{forms: fake.New(now)}
	})
}

func play(t *testing.T, open func(now func() time.Time) house) {
	raw, err := os.ReadFile("../../testdata/scripts.json")
	if err != nil {
		t.Fatal(err)
	}
	spec, err := august.Load()
	if err != nil {
		t.Fatal(err)
	}
	var scripts []script
	if err := strict(raw, &scripts); err != nil || len(scripts) == 0 {
		t.Fatal(len(scripts), err)
	}
	for n, s := range scripts {
		t.Run(s.Name, func(t *testing.T) {
			base := time.Now().UTC().Truncate(time.Second)
			var later time.Duration
			now := func() time.Time { return base.Add(later) }
			h := open(now)
			kept := map[string]string{"lead": h.seat(t, "Mill Lead", "lead"), "reader": h.seat(t, "Mill Reader", "reader")}
			var made []string
			var follower *august.Follower
			ids := 0
			id := func(n2 int) string { return fmt.Sprintf("%06x%06x", n+1, n2) }
			said := func(text string) string { return expand(text, made, id, kept, base) }
			for i, st := range s.Steps {
				for role, player := range st.Seat {
					h.seat(t, role, player)
				}
				for role, player := range st.Twin {
					h.twin(t, role, player)
				}
				if st.Gone != "" {
					h.end(t, st.Gone)
				}
				later = 0
				if st.Later != "" {
					if later, err = time.ParseDuration(st.Later); err != nil {
						t.Fatal(err)
					}
				}
				args := make([]string, len(st.Run))
				for k, arg := range st.Run {
					args[k] = said(arg)
				}
				figaroID, forms := h.enter(t, st.As)
				var out bytes.Buffer
				code := 0
				for at, value := range st.Hand {
					byHand(t, forms(st.As), said(at), value, said)
				}
				if st.Tick {
					if follower == nil {
						follower = (&august.Desk{Spec: spec, Forms: forms(st.As), Now: now, NewID: august.RandomID}).Follower(true)
					}
					tick(t, follower, forms(st.As), &out)
				}
				if st.Run == nil {
					h.enter(t, st.As)
				} else if code = run(context.Background(), &app{
					forms:  func(person string) august.Forms { return minting{forms(person), &made} },
					figaro: figaroID,
					user:   st.As,
					now:    now,
					newID:  func() string { ids++; return id(ids) },
					read:   func(_ string, in io.Reader) ([]byte, error) { return io.ReadAll(in) },
					in:     strings.NewReader(st.Stdin + strings.Repeat("grain ", st.Fill)),
					out:    &out,
					err:    &out,
				}, args); code != st.Exit {
					t.Fatalf("step %d, %s %q: exit %d, want %d\n%s", i+1, st.As, args, code, st.Exit, &out)
				}
				for _, want := range st.Has {
					if !strings.Contains(out.String(), said(want)) {
						t.Errorf("step %d, %s %q: no %q in\n%s", i+1, st.As, args, said(want), &out)
					}
				}
				for _, no := range st.Not {
					if strings.Contains(out.String(), said(no)) {
						t.Errorf("step %d, %s %q: %q in\n%s", i+1, st.As, args, said(no), &out)
					}
				}
				if st.Keep != "" {
					kept[st.Keep] = strings.Fields(out.String())[0]
				}
			}
		})
	}
}

var token = regexp.MustCompile(`@[0-9]+\b|#[0-9]+\b|\$\+[0-9]+h|\$[a-z]+`)

func expand(text string, made []string, id func(int) string, kept map[string]string, base time.Time) string {
	return token.ReplaceAllStringFunc(text, func(s string) string {
		var n int
		switch {
		case strings.HasPrefix(s, "$+"):
			fmt.Sscanf(s, "$+%dh", &n)
			return base.Add(time.Duration(n) * time.Hour).Format(time.RFC3339)
		case strings.HasPrefix(s, "$"):
			return kept[s[1:]]
		case strings.HasPrefix(s, "#"):
			fmt.Sscanf(s, "#%d", &n)
			return "#" + id(n)
		}
		fmt.Sscanf(s, "@%d", &n)
		if n > len(made) {
			return fmt.Sprintf("@%032x", n)
		}
		return made[n-1]
	})
}

type fakeHouse struct{ forms *fake.Forms }

var players = map[string]string{
	"lead": strings.Repeat("a", 32), "reader": strings.Repeat("b", 32),
	"lane": strings.Repeat("c", 32), "heir": strings.Repeat("f", 32),
}

func (h *fakeHouse) seat(t *testing.T, role, player string) string {
	for i, p := range h.forms.Held {
		if p.Name == role {
			h.forms.Held[i].Holder = players[player]
			return p.Form
		}
	}
	h.twin(t, role, player)
	return h.forms.Held[len(h.forms.Held)-1].Form
}

func (h *fakeHouse) twin(t *testing.T, role, player string) {
	form := fmt.Sprintf("@%030xff", len(h.forms.Held)+1)
	h.forms.Held = append(h.forms.Held, august.Post{Role: august.Role{Form: form, Name: role}, Holder: players[player]})
	if err := h.forms.Put(form, map[string]any{"name": role, "target-aria": players[player]}); err != nil {
		t.Fatal(err)
	}
}

func (h *fakeHouse) end(_ *testing.T, role string) {
	h.forms.Held = slices.DeleteFunc(h.forms.Held, func(p august.Post) bool { return p.Name == role })
}

func (h *fakeHouse) enter(_ *testing.T, player string) (string, func(string) august.Forms) {
	id := players[player]
	return id, func(person string) august.Forms {
		h.forms.By = august.Caller{Figaro: id}
		h.forms.Figaros = map[string]string{}
		for name, id := range players {
			h.forms.Figaros[id] = "chat of " + name
		}
		if id == "" {
			h.forms.By.Person = person
		}
		return h.forms
	}
}

func TestEveryCommandHelps(t *testing.T) {
	for _, v := range verbs {
		var out bytes.Buffer
		if code := run(context.Background(), &app{out: &out, err: &out}, []string{v.name, "--help"}); code != 0 {
			t.Errorf("%s --help: exit %d", v.name, code)
		}
		for _, want := range []string{"usage: august " + v.name, "august " + v.name, "--json"} {
			if !strings.Contains(out.String(), want) {
				t.Errorf("%s --help lacks %q", v.name, want)
			}
		}
	}
}

func TestSpecIsPrintedAsJSON(t *testing.T) {
	var out bytes.Buffer
	code := run(context.Background(), &app{forms: func(string) august.Forms { return nil }, out: &out, err: &out}, []string{"spec", "--json"})
	if code != 0 || !json.Valid(out.Bytes()) {
		t.Errorf("exit %d, %.200s", code, &out)
	}
}

func byHand(t *testing.T, forms august.Forms, at string, value any, said func(string) string) {
	t.Helper()
	form, path, _ := strings.Cut(at, " ")
	b, err := forms.Read(context.Background(), form)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(b.Keys)
	var keys map[string]any
	if err := json.Unmarshal(raw, &keys); err != nil {
		t.Fatal(err)
	}
	steps := strings.Split(strings.ReplaceAll(path, "#", ""), ".")
	in := keys
	for _, key := range steps[:len(steps)-1] {
		if in[key] == nil {
			in[key] = map[string]any{}
		}
		in = in[key].(map[string]any)
	}
	last := steps[len(steps)-1]
	if raw, _ := json.Marshal(value); value == nil {
		delete(in, last)
	} else if err := json.Unmarshal([]byte(said(string(raw))), &value); err != nil {
		t.Fatal(err)
	} else {
		in[last] = value
	}
	if err := forms.Write(context.Background(), form, b, keys); err != nil {
		t.Fatal(err)
	}
}

func tick(t *testing.T, f *august.Follower, forms august.Forms, out *bytes.Buffer) {
	t.Helper()
	ctx := context.Background()
	mended, _, err := f.Tick(ctx, func(context.Context) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	fmt.Fprintln(out, len(mended), "mended")
	listed, err := forms.Named(ctx, "august ")
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range listed {
		b, err := forms.Read(ctx, l.Form)
		if err != nil {
			t.Fatal(err)
		}
		for _, key := range []string{"august_index", "august_waits"} {
			if raw, _ := json.Marshal(b.Keys[key]); b.Keys[key] != nil {
				fmt.Fprintf(out, "%s %s\n", l.Name, raw)
			}
		}
	}
}
