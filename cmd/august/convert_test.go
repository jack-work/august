package main

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/jack-work/august"
	"github.com/jack-work/august/internal/fake"
)

func TestConvertTellsAScriptWhatWasNotCarried(t *testing.T) {
	forms := fake.New(time.Now)
	house := &fakeHouse{forms: forms}
	house.seat(t, "Mill Lead", "lead")
	for _, r := range []struct {
		name, state string
		exit        int
		has         []string
	}{
		{"all of it would go", "posted", 0, []string{"would become", "Sweep", "1 to carry", "0 stopped"}},
		{"one is not understood", "parked", exitRefused, []string{"STOP", "parked", "0 to carry", "1 stopped"}},
	} {
		t.Run(r.name, func(t *testing.T) {
			from, err := forms.Mint(context.Background(), map[string]any{"name": "old", "queue": map[string]any{
				"sweep": map[string]any{"title": "Sweep", "owner": "Mill Lead", "state": r.state},
			}})
			if err != nil {
				t.Fatal(err)
			}
			id, open := house.enter(t, "lead")
			var out bytes.Buffer
			code := run(context.Background(), &app{
				forms: open, figaro: id, now: time.Now, newID: august.RandomID, out: &out, err: &out,
				read: func(string, io.Reader) ([]byte, error) {
					return []byte(`{"roles": {"Mill Lead": "Mill Lead"}, "states": {"posted": "new"}, "priorities": {"": "next"}}`), nil
				},
			}, []string{"convert", "--from", from, "--table", "names.json"})
			if code != r.exit {
				t.Errorf("exit %d, want %d", code, r.exit)
			}
			for _, want := range r.has {
				if !strings.Contains(out.String(), want) {
					t.Errorf("no %q in\n%s", want, &out)
				}
			}
		})
	}
}
