package figaro

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jack-work/figaro/api/form"
	"github.com/jack-work/figaro/api/rpc"
	"github.com/jack-work/figaro/api/transport"
	"github.com/jack-work/figaro/sdk"

	"github.com/jack-work/august"
)

type Forms struct {
	Socket string
	Person string

	angelus *sdk.Angelus
	whole   map[string]bool
}

func Socket() string {
	runtime := cmp.Or(os.Getenv("XDG_RUNTIME_DIR"), filepath.Join("/run/user", strconv.Itoa(os.Getuid())))
	return cmp.Or(os.Getenv("AUGUST_FIGARO"), filepath.Join(runtime, "figaro", "angelus.sock"))
}

func (f *Forms) dial() (*sdk.Angelus, error) {
	if f.angelus == nil {
		a, err := sdk.DialAngelus(transport.UnixEndpoint(f.Socket))
		if err != nil {
			return nil, fmt.Errorf("no figaro answers at %s: %w", f.Socket, err)
		}
		f.angelus = a
	}
	return f.angelus, nil
}

func (f *Forms) Read(ctx context.Context, ref string) (august.Board, error) {
	a, err := f.dial()
	if err != nil {
		return august.Board{}, err
	}
	r, err := a.FormQuiet(ctx, ref)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			return august.Board{}, fmt.Errorf("%w: %v", august.ErrNoForm, err)
		}
		return august.Board{}, err
	}
	keys, err := keysOf(r.Snapshot)
	return august.Board{Keys: keys, Version: r.Version}, err
}

func (f *Forms) Write(ctx context.Context, ref string, from august.Board, to map[string]any) error {
	if from.Version == 0 {
		return fmt.Errorf("%s was read without a version and is not written", ref)
	}
	patch, err := Patch(from.Keys, to)
	if err != nil {
		return err
	}
	a, err := sdk.DialAria(sdk.Addr{Endpoint: transport.UnixEndpoint(f.Socket), ID: ref}, nil)
	if err != nil {
		return err
	}
	defer a.Close()
	if _, err := a.Set(ctx, patch, from.Version); err != nil {
		if strings.Contains(err.Error(), "form moved") {
			return fmt.Errorf("%w: %v", august.ErrMoved, err)
		}
		return err
	}
	return nil
}

func (f *Forms) Mint(ctx context.Context, keys map[string]any) (string, error) {
	a, err := f.dial()
	if err != nil {
		return "", err
	}
	patch, err := Patch(nil, keys)
	if err != nil {
		return "", err
	}
	r, err := a.FormCreate(ctx, "", nil, &patch)
	if err != nil {
		return "", err
	}
	return r.FormID, nil
}

func (f *Forms) Named(ctx context.Context, prefix string) ([]august.Listed, error) {
	a, err := f.dial()
	if err != nil {
		return nil, err
	}
	r, err := a.ListGlobal(ctx)
	if err != nil {
		return nil, err
	}
	var out []august.Listed
	for _, row := range r.Figaros {
		if strings.HasPrefix(row.ID, "@") && strings.HasPrefix(row.Name, prefix) {
			out = append(out, august.Listed{Form: row.ID, Name: row.Name, Written: row.LastActive})
		}
	}
	slices.SortFunc(out, func(a, b august.Listed) int { return strings.Compare(a.Form, b.Form) })
	return out, nil
}

func (f *Forms) Full(ctx context.Context, form string) (string, error) {
	if f.whole[form] {
		return form, nil
	}
	a, err := f.dial()
	if err != nil {
		return "", err
	}
	r, err := a.ListGlobal(ctx)
	if err != nil {
		return "", err
	}
	var fits []string
	for _, row := range r.Figaros {
		if row.ID == form {
			if f.whole == nil {
				f.whole = map[string]bool{}
			}
			f.whole[form] = true
			return form, nil
		}
		if strings.HasPrefix(row.ID, form) {
			fits = append(fits, row.ID)
		}
	}
	return august.OnlyOne(form, fits)
}

func (f *Forms) Caller(ctx context.Context) (august.Caller, error) {
	id := rpc.CallerFromEnv()
	if id == "" {
		return august.Caller{Person: f.Person}, nil
	}
	return august.Caller{Figaro: id}, nil
}

func (f *Forms) Posts(ctx context.Context) ([]august.Post, error) {
	a, err := f.dial()
	if err != nil {
		return nil, err
	}
	r, err := a.ListGlobal(ctx)
	if err != nil {
		return nil, err
	}
	var out []august.Post
	for _, row := range r.Figaros {
		if row.TargetAria != "" && row.Name != "" && strings.HasPrefix(row.ID, "@") {
			out = append(out, august.Post{Role: august.Role{Form: row.ID, Name: row.Name}, Holder: row.TargetAria})
		}
	}
	return out, nil
}

func (f *Forms) Figaro(ctx context.Context, id string) (string, bool, error) {
	a, err := f.dial()
	if err != nil {
		return "", false, err
	}
	r, err := a.ListGlobal(ctx)
	if err != nil {
		return "", false, err
	}
	for _, row := range r.Figaros {
		if row.ID == id && row.ReapedAt == 0 {
			return cmp.Or(row.Mantra, row.Handle), true, nil
		}
	}
	return "", false, nil
}

func (f *Forms) Tell(ctx context.Context, id, said string) error {
	a, err := sdk.DialAria(sdk.Addr{Endpoint: transport.UnixEndpoint(f.Socket), ID: id}, nil)
	if err != nil {
		return err
	}
	defer a.Close()
	_, _, err = a.Qua(ctx, said, nil)
	return err
}

func (f *Forms) History(ctx context.Context, ref string) ([]august.Writing, error) {
	a, err := f.dial()
	if err != nil {
		return nil, err
	}
	var out []august.Writing
	var state form.Snapshot
	for after := uint64(0); ; {
		page, err := a.FormLog(ctx, rpc.FormLogRequest{FigaroID: ref, After: after})
		if err != nil {
			return nil, err
		}
		if page.Floor > 1 {
			return nil, fmt.Errorf("figaro keeps it from version %d only", page.Floor)
		}
		for _, rec := range page.Records {
			state = state.Apply(rec.Patch)
			keys, err := keysOf(state)
			if err != nil {
				return nil, err
			}
			at, _ := time.Parse(time.RFC3339Nano, rec.At)
			by := august.Caller{Figaro: rec.By.Aria}
			for _, role := range rec.By.Roles {
				by.Roles = append(by.Roles, august.Role{Form: role.ID, Name: role.Name})
			}
			out = append(out, august.Writing{Version: rec.Version, At: at, By: by, Keys: keys})
			after = rec.Version
		}
		if !page.More || len(page.Records) == 0 {
			return out, nil
		}
	}
}

func Patch(before, after map[string]any) (form.Patch, error) {
	old, err := snapshot(before)
	if err != nil {
		return form.Patch{}, err
	}
	next, err := snapshot(after)
	return next.Diff(old), err
}

func snapshot(keys map[string]any) (form.Snapshot, error) {
	var s form.Snapshot
	if keys == nil {
		return s, nil
	}
	raw, err := json.Marshal(keys)
	if err != nil {
		return s, err
	}
	err = json.Unmarshal(raw, &s)
	return s, err
}

func keysOf(s form.Snapshot) (map[string]any, error) {
	raw, err := json.Marshal(s)
	if err != nil {
		return nil, err
	}
	var keys map[string]any
	err = json.Unmarshal(raw, &keys)
	return keys, err
}
