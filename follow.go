package august

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
)

var errListing = errors.New("figaro does not list its forms")

type Follower struct {
	desk    *Desk
	deliver bool
	seen    map[string]int64
	tried   map[string]time.Time
}

func (d *Desk) Follower(deliver bool) *Follower {
	return &Follower{desk: d, deliver: deliver, tried: map[string]time.Time{}}
}

func (f *Follower) Tick(ctx context.Context, settle func(context.Context) error) ([]IndexReport, []Delivery, error) {
	listed, err := f.desk.forms().Named(ctx, namedAs)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %w", errListing, err)
	}
	mended, failed := f.mendAll(ctx, listed, settle)
	if !f.deliver {
		return mended, nil, failed
	}
	told, err := f.deliverAll(ctx, listed)
	return mended, told, errors.Join(failed, err)
}

func (f *Follower) deliverAll(ctx context.Context, listed []Listed) ([]Delivery, error) {
	d := f.desk
	var told []Delivery
	var failed []error
	open := map[string]bool{}
	for _, l := range listed {
		if !strings.HasPrefix(l.Name, waitsNamed) {
			continue
		}
		b, err := d.forms().Read(ctx, l.Form)
		if err != nil {
			failed = append(failed, fmt.Errorf("%s: %w", l.Name, err))
			continue
		}
		closed := asObject(asObject(b.Keys[d.Spec.WaitsKey])["closed"])
		for _, id := range sorted(closed) {
			at, _ := clock(asObject(closed[id])["at"])
			open[id] = true
			if now := d.Now(); now.Sub(at) < leftToOthers || now.Sub(f.tried[id]) < leftToOthers {
				continue
			}
			f.tried[id] = d.Now()
			one, err := d.Deliver(ctx, text(asObject(closed[id])["issue"]))
			if err != nil {
				failed = append(failed, fmt.Errorf("%s: %w", id, err))
			} else if one.Told {
				told = append(told, one)
			}
		}
	}
	maps.DeleteFunc(f.tried, func(id string, _ time.Time) bool { return !open[id] })
	return told, errors.Join(failed...)
}

func (f *Follower) mendAll(ctx context.Context, listed []Listed, settle func(context.Context) error) (mended []IndexReport, err error) {
	d := f.desk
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
		var one IndexReport
		var err error
		switch {
		case strings.HasPrefix(l.Name, indexNamed):
			one, err = f.mend(ctx, l.Form, changed, written, first)
		case strings.HasPrefix(l.Name, waitsNamed):
			one, err = d.waits(ctx, l.Form, changed, first, true)
		}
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

func (f *Follower) mend(ctx context.Context, index string, changed []string, written map[string]int64, whole bool) (IndexReport, error) {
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
	look := slices.Clone(changed)
	for _, entry := range asObject(asObject(b.Keys[d.Spec.IndexKey])["issues"]) {
		form := text(asObject(entry)["form"])
		if _, listed := written[form]; !listed && formShape.MatchString(form) && !slices.Contains(look, form) {
			look = append(look, form)
		}
	}
	differs, err := d.index(ctx, index, role.Form, look, whole, true)
	return IndexReport{Form: index, Owner: role, Issues: len(asObject(asObject(b.Keys[d.Spec.IndexKey])["issues"])), Differs: differs}, err
}

func (d *Desk) Follow(ctx context.Context, every, settle time.Duration, deliver bool, say func([]IndexReport, []Delivery, error)) error {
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
	f, last := d.Follower(deliver), ""
	for {
		mended, sent, err := f.Tick(ctx, wait(settle))
		switch {
		case ctx.Err() != nil:
			return nil
		case errors.Is(err, errListing):
			return err
		}
		if told := fmt.Sprint(err); len(mended)+len(sent) > 0 || err != nil && told != last {
			say(mended, sent, err)
			last = told
		}
		if wait(every)(ctx) != nil {
			return nil
		}
	}
}
