package fake

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/jack-work/figaro/api/form"

	"github.com/jack-work/august"
	"github.com/jack-work/august/internal/figaro"
)

type Forms struct {
	By        august.Caller
	Held      []august.Post
	Now       func() time.Time
	Patch     func(before, after map[string]any) (form.Patch, error)
	Meanwhile func(*Forms) error
	Backwards bool
	Figaros   map[string]string
	Said      []string
	Deaf      bool
	Asked     int

	held  map[string][]august.Writing
	state map[string]form.Snapshot
	order []string
}

func New(now func() time.Time) *Forms {
	return &Forms{Now: now, Patch: figaro.Patch, held: map[string][]august.Writing{}, state: map[string]form.Snapshot{}}
}

func (f *Forms) Caller(context.Context) (august.Caller, error) {
	return august.Caller{Figaro: f.By.Figaro, Person: f.By.Person}, nil
}

func (f *Forms) Posts(context.Context) ([]august.Post, error) { return slices.Clone(f.Held), nil }

func (f *Forms) writer() august.Caller {
	by := august.Caller{Figaro: f.By.Figaro, Person: f.By.Person}
	for _, p := range f.Held {
		if by.Figaro != "" && p.Holder == by.Figaro {
			by.Roles = append(by.Roles, p.Role)
		}
	}
	return by
}

func (f *Forms) Named(_ context.Context, prefix string) ([]august.Listed, error) {
	var out []august.Listed
	for _, id := range f.order {
		if name, _ := f.last(id).Keys["name"].(string); strings.HasPrefix(name, prefix) {
			out = append(out, august.Listed{Form: id, Name: name, Written: int64(f.last(id).Version)})
		}
	}
	if f.Backwards {
		slices.Reverse(out)
	}
	return out, nil
}

func (f *Forms) Read(ctx context.Context, id string) (august.Board, error) {
	if full, err := f.Full(ctx, id); err == nil {
		id = full
	}
	if f.held[id] == nil {
		return august.Board{}, fmt.Errorf("%s: %w", id, august.ErrNoForm)
	}
	keys, err := copied(f.last(id).Keys)
	return august.Board{Keys: keys, Version: f.last(id).Version}, err
}

func (f *Forms) History(_ context.Context, id string) ([]august.Writing, error) {
	return slices.Clone(f.held[id]), nil
}

func (f *Forms) Mint(_ context.Context, keys map[string]any) (string, error) {
	id := fmt.Sprintf("@%032x", len(f.order)+1)
	f.order = append(f.order, id)
	return id, f.apply(id, nil, keys)
}

func (f *Forms) Write(_ context.Context, id string, from august.Board, to map[string]any) error {
	if f.Meanwhile != nil {
		if err := f.Meanwhile(f); err != nil {
			return err
		}
	}
	if patch, err := f.Patch(from.Keys, to); err != nil || patch.IsIdentity() {
		return err
	}
	if at := f.last(id).Version; at != from.Version {
		return fmt.Errorf("%w: at version %d, not %d", august.ErrMoved, at, from.Version)
	}
	return f.apply(id, from.Keys, to)
}

func (f *Forms) Put(id string, keys map[string]any) error {
	if f.held[id] == nil {
		f.order = append(f.order, id)
		return f.apply(id, nil, keys)
	}
	return f.apply(id, f.last(id).Keys, keys)
}

func (f *Forms) last(id string) august.Writing {
	if len(f.held[id]) == 0 {
		return august.Writing{}
	}
	return f.held[id][len(f.held[id])-1]
}

func (f *Forms) apply(id string, from, to map[string]any) error {
	patch, err := f.Patch(from, to)
	if err != nil {
		return err
	}
	f.state[id] = f.state[id].Apply(patch)
	keys, err := copied(f.state[id])
	if err != nil {
		return err
	}
	f.held[id] = append(f.held[id], august.Writing{Version: f.last(id).Version + 1, At: f.Now(), By: f.writer(), Keys: keys})
	return nil
}

func copied(from any) (map[string]any, error) {
	raw, err := json.Marshal(from)
	if err != nil {
		return nil, err
	}
	var keys map[string]any
	err = json.Unmarshal(raw, &keys)
	return keys, err
}

func (f *Forms) Clone() *Forms {
	out := *f
	out.held, out.state, out.order, out.Held = maps.Clone(f.held), maps.Clone(f.state), slices.Clone(f.order), slices.Clone(f.Held)
	for id, log := range out.held {
		out.held[id] = slices.Clip(log)
	}
	return &out
}

func (f *Forms) Indexes() []string {
	var out []string
	for _, id := range f.order {
		if f.last(id).Keys["august_index"] != nil {
			out = append(out, id)
		}
	}
	return out
}

func (f *Forms) Kill(id string) {
	delete(f.held, id)
	delete(f.state, id)
	f.order = slices.DeleteFunc(f.order, func(one string) bool { return one == id })
}

func (f *Forms) Figaro(_ context.Context, id string) (string, bool, error) {
	name, there := f.Figaros[id]
	return name, there, nil
}

func (f *Forms) Tell(_ context.Context, id, said string) error {
	f.Asked++
	if f.Deaf {
		return errors.New("it does not take a message")
	}
	f.Said = append(f.Said, id+" "+said)
	return nil
}

func (f *Forms) Full(_ context.Context, form string) (string, error) {
	var fits []string
	for _, id := range f.order {
		if id == form {
			return form, nil
		}
		if strings.HasPrefix(id, form) {
			fits = append(fits, id)
		}
	}
	return august.OnlyOne(form, fits)
}
