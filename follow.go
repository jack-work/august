package august

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

var errListing = errors.New("figaro does not list its forms")

type Follower struct {
	desk *Desk
	seen map[string]int64
}

func (d *Desk) Follower() *Follower { return &Follower{desk: d} }

func (f *Follower) Tick(ctx context.Context, settle func(context.Context) error) (mended []IndexReport, err error) {
	d := f.desk
	listed, err := d.forms().Named(ctx, namedAs)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errListing, err)
	}
	written, first := map[string]int64{}, f.seen == nil
	for _, l := range listed {
		if isIssue(l) {
			written[l.Form] = l.Written
		}
	}
	changed := slices.DeleteFunc(sorted(written), func(form string) bool {
		at, known := f.seen[form]
		return known && at == written[form]
	})
	for _, form := range sorted(f.seen) {
		if _, still := written[form]; !still {
			changed = append(changed, form)
		}
	}
	if len(changed) == 0 && !first {
		return nil, nil
	}
	if err := settle(ctx); err != nil {
		return nil, err
	}
	var failed []error
	for _, l := range listed {
		if !strings.HasPrefix(l.Name, indexNamed) {
			continue
		}
		one, err := f.mend(ctx, l.Form, changed, first)
		if err != nil {
			failed = append(failed, fmt.Errorf("%s: %w", l.Name, err))
		}
		if len(one.Differs) > 0 {
			mended = append(mended, one)
		}
	}
	if len(failed) == 0 {
		f.seen = written
	}
	return mended, errors.Join(failed...)
}

func (f *Follower) mend(ctx context.Context, index string, changed []string, whole bool) (IndexReport, error) {
	d := f.desk
	b, err := d.forms().Read(ctx, index)
	if err != nil {
		return IndexReport{}, err
	}
	owner := asObject(asObject(b.Keys[d.Spec.IndexKey])["owner"])
	role := Role{text(owner["form"]), text(owner["name"])}
	if to, err := d.pointer(ctx, role.Form); err != nil || to != index {
		return IndexReport{}, err
	}
	differs, err := d.index(ctx, index, role.Form, slices.Clone(changed), whole, true)
	return IndexReport{Form: index, Owner: role, Issues: len(asObject(asObject(b.Keys[d.Spec.IndexKey])["issues"])), Differs: differs}, err
}

func (d *Desk) Follow(ctx context.Context, every, settle time.Duration, say func([]IndexReport, error)) error {
	wait := func(long time.Duration) func(context.Context) error {
		return func(ctx context.Context) error {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(long):
				return nil
			}
		}
	}
	f, last := d.Follower(), ""
	for {
		mended, err := f.Tick(ctx, wait(settle))
		switch {
		case ctx.Err() != nil:
			return nil
		case errors.Is(err, errListing):
			return err
		}
		if told := fmt.Sprint(err); len(mended) > 0 || err != nil && told != last {
			say(mended, err)
			last = told
		}
		if wait(every)(ctx) != nil {
			return nil
		}
	}
}
