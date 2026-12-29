package august

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"time"
)

type IndexWork int

const (
	Compare IndexWork = iota
	Rebuild
	Make
)

type IndexReport struct {
	Form    string   `json:"form"`
	Owner   Role     `json:"owner"`
	Issues  int      `json:"issues"`
	Differs []string `json:"differs"`
}

const indexNamed = namedAs + "index "

func (d *Desk) pointer(ctx context.Context, role string) (string, error) {
	b, err := d.forms().Read(ctx, role)
	if errors.Is(err, ErrNoForm) {
		return "", nil
	}
	to := text(b.Keys[d.Spec.PointerKey])
	if err == nil && to != "" && !formShape.MatchString(to) {
		return "", fmt.Errorf("%s of %s is no form: %q", d.Spec.PointerKey, role, to)
	}
	return to, err
}

func (d *Desk) follow(ctx context.Context, before World, touched []string) {
	owners := map[string]Role{}
	note := func(keys object) {
		for _, body := range d.issuesOn(keys) {
			owner := asObject(body["owner"])
			owners[text(owner["form"])] = Role{text(owner["form"]), text(owner["name"])}
		}
	}
	for _, form := range touched {
		note(before[form])
		b, err := d.forms().Read(ctx, form)
		if err != nil {
			d.Behind = append(d.Behind, fmt.Errorf("the index was not looked at: %w", err))
			return
		}
		note(b.Keys)
	}
	for _, form := range sorted(owners) {
		index, err := d.pointer(ctx, form)
		if err == nil && index != "" {
			_, err = d.index(ctx, index, form, touched, false, true)
		}
		if err != nil {
			d.Behind = append(d.Behind, fmt.Errorf("the index of %s is behind (august index --owner %s --repair): %w", owners[form].Name, form, err))
		}
	}
}

func (d *Desk) issuesOn(keys object) map[string]object {
	body := asObject(keys[d.Spec.FormKey])
	out := map[string]object{}
	if body == nil {
		return out
	}
	out[text(body["id"])] = body
	for key, item := range asObject(body["children"]) {
		if item := asObject(item); item["form"] == nil {
			out[key] = item
		}
	}
	return out
}

func (d *Desk) index(ctx context.Context, index, owner string, forms []string, whole, write bool) ([]string, error) {
	for range tries {
		board, err := d.forms().Read(ctx, index)
		if err != nil {
			return nil, err
		}
		if whole {
			if forms, err = d.issues(ctx); err != nil {
				return nil, err
			}
		}
		held := asObject(board.Keys[d.Spec.IndexKey])
		if held == nil || asObject(held["owner"])["form"] != owner {
			return nil, fmt.Errorf("%s is no index of %s", index, owner)
		}
		now := d.Now().UTC().Truncate(time.Second)
		old := asObject(held["issues"])
		next := object{}
		if !whole {
			maps.Copy(next, old)
			maps.DeleteFunc(next, func(_ string, entry any) bool { return slices.Contains(forms, text(asObject(entry)["form"])) })
		}
		boards := map[string]Board{}
		for look := slices.Clone(forms); len(look) > 0; look = look[1:] {
			form := look[0]
			if _, seen := boards[form]; seen {
				continue
			}
			b, err := d.fetch(ctx, form, boards)
			if err != nil {
				return nil, err
			}
			if copied, err := d.isCopy(ctx, form, b.Keys, boards); err != nil {
				return nil, err
			} else if copied {
				continue
			}
			for id, body := range d.issuesOn(b.Keys) {
				if asObject(body["owner"])["form"] == owner {
					next[id] = d.entry(ctx, form, id, b.Keys, body, asObject(old[id]), now)
				}
			}
			for id, child := range asObject(asObject(b.Keys[d.Spec.FormKey])["children"]) {
				if to := text(asObject(child)["form"]); to != "" && next[id] == nil && !whole {
					look = append(look, to)
				}
			}
		}
		d.expire(next, now)
		next = copied(World{"": next})[""]
		differs := differing(old, next, func(entry any) bool { return d.isOver(entry, now) })
		if !write || reflect.DeepEqual(old, next) || len(old)+len(next) == 0 {
			return differs, nil
		}
		keys := copied(World{"": board.Keys})[""]
		asObject(keys[d.Spec.IndexKey])["issues"] = next
		if len(next) == 0 {
			delete(asObject(keys[d.Spec.IndexKey]), "issues")
		}
		err = d.forms().Write(ctx, index, board, keys)
		if !errors.Is(err, ErrMoved) {
			return differs, err
		}
	}
	return nil, fmt.Errorf("%w, %d times in a row", ErrMoved, tries)
}

func (d *Desk) isCopy(ctx context.Context, form string, keys object, boards map[string]Board) (bool, error) {
	parent := text(asObject(keys[d.Spec.FormKey])["parent"])
	up, _, _ := strings.Cut(parent, "#")
	if parent == "" {
		return false, nil
	}
	above, seen := boards[up]
	if !seen {
		var err error
		if above, err = d.forms().Read(ctx, up); errors.Is(err, ErrNoForm) {
			return false, nil
		} else if err != nil {
			return false, err
		}
	}
	c := d.Spec.examine(World{form: keys, up: above.Keys}, nil)
	copied, _ := c.isCopy(c.nodes[form+"#"+text(asObject(keys[d.Spec.FormKey])["id"])])
	return copied, nil
}

func differing(old, next object, over func(any) bool) []string {
	var out []string
	for _, id := range sorted(next) {
		if !reflect.DeepEqual(old[id], next[id]) {
			out = append(out, id)
		}
	}
	for _, id := range sorted(old) {
		if next[id] == nil && !over(old[id]) {
			out = append(out, id)
		}
	}
	return out
}

func (d *Desk) isOver(entry any, now time.Time) bool {
	at, ok := clock(asObject(entry)["closed_at"])
	return ok && at.AddDate(0, 0, d.Spec.Limits.IndexDays).Before(now)
}

func (d *Desk) expire(issues object, now time.Time) {
	maps.DeleteFunc(issues, func(_ string, entry any) bool { return d.isOver(entry, now) })
}

func (d *Desk) entry(ctx context.Context, form, id string, keys, body, old object, now time.Time) object {
	root := asObject(keys[d.Spec.FormKey])
	claim, closing := asObject(body["claim"]), asObject(body["close"])
	out := object{"form": form, "asked_at": asObject(body["asked"])["at"]}
	for _, name := range []string{"title", "type", "state", "priority", "blocks", "after", "not_before", "answerer", "verdict", "parent"} {
		out[name] = body[name]
	}
	if root["id"] != id {
		out["parent"] = form + "#" + text(root["id"])
	}
	out["holder"], out["until"], out["result"], out["offered"] = claim["by"], claim["until"], closing["result"], body["offered"]
	var children []any
	for _, key := range sorted(asObject(body["children"])) {
		if asObject(asObject(body["children"])[key])["moved"] == true {
			continue
		}
		at := form
		if to := text(asObject(asObject(body["children"])[key])["form"]); to != "" {
			at = to
		}
		children = append(children, at+"#"+key)
	}
	if children != nil {
		out["children"] = children
	}
	if said := len(asObject(body["comments"])); said > 0 {
		out["comments"] = said
	}
	if closing != nil {
		out["closed_at"] = old["closed_at"]
		if old["closed_at"] == nil {
			out["closed_at"] = d.closedAt(ctx, form, id, now).Format(time.RFC3339)
		}
	}
	maps.DeleteFunc(out, func(_ string, value any) bool { return value == nil })
	return out
}

func (d *Desk) closedAt(ctx context.Context, form, id string, now time.Time) time.Time {
	log, err := d.forms().History(ctx, form)
	if err != nil {
		return now
	}
	at := now
	for i := len(log) - 1; i >= 0 && d.issuesOn(log[i].Keys)[id]["state"] == "closed"; i-- {
		at = log[i].At
	}
	return at.UTC().Truncate(time.Second)
}

func (d *Desk) Index(ctx context.Context, owner string, do IndexWork) ([]IndexReport, error) {
	_, posts, err := d.who(ctx)
	if err != nil {
		return nil, err
	}
	roles := make([]Role, len(posts))
	for i, p := range posts {
		roles[i] = p.Role
	}
	if owner != "" {
		role, err := roleNamed(posts, owner)
		if err != nil {
			return nil, err
		}
		roles = []Role{role}
	}
	var out []IndexReport
	for _, role := range roles {
		index, err := d.pointer(ctx, role.Form)
		if err != nil {
			return nil, err
		}
		pointed := index
		if do == Make && index != "" {
			if _, err := d.forms().Read(ctx, index); errors.Is(err, ErrNoForm) {
				index = ""
			} else if err != nil {
				return nil, err
			}
		}
		switch {
		case do == Make && index != "":
			return nil, fmt.Errorf("%w: %s has its index already, %s", ErrInput, role.Name, index)
		case do == Make:
			if index, err = d.makeIndex(ctx, role); err != nil {
				return nil, err
			}
		case index == "" && owner != "":
			return nil, fmt.Errorf("%w: %s has no index, its queue has not moved", ErrInput, role.Name)
		case index == "":
			continue
		}
		differs, err := d.index(ctx, index, role.Form, nil, true, do != Compare)
		if err != nil {
			return nil, fmt.Errorf("the index %s of %s: %w", index, role.Name, err)
		}
		if do == Make {
			if err := d.point(ctx, role.Form, pointed, index); err != nil {
				return nil, fmt.Errorf("the index form %s is made and %s does not point to it: %w", index, role.Name, err)
			}
			if _, err := d.index(ctx, index, role.Form, nil, true, true); err != nil {
				return nil, fmt.Errorf("%s points to its index and that may lack the newest issues (august index --owner %s --repair): %w", role.Name, role.Form, err)
			}
			differs = nil
		}
		b, err := d.forms().Read(ctx, index)
		if err != nil {
			return nil, err
		}
		out = append(out, IndexReport{index, role, len(asObject(asObject(b.Keys[d.Spec.IndexKey])["issues"])), differs})
	}
	return out, nil
}

func (d *Desk) makeIndex(ctx context.Context, role Role) (string, error) {
	return d.forms().Mint(ctx, object{
		"name":          indexNamed + role.Name,
		d.Spec.IndexKey: object{"spec": d.Spec.Version, "owner": role.object()},
	})
}

func (d *Desk) point(ctx context.Context, role, was, index string) error {
	var err error
	for range tries {
		var b Board
		if b, err = d.forms().Read(ctx, role); err != nil {
			return err
		}
		if now := text(b.Keys[d.Spec.PointerKey]); now != was {
			return fmt.Errorf("another gave it the index %s meanwhile", now)
		}
		keys := maps.Clone(b.Keys)
		keys[d.Spec.PointerKey] = index
		if err = d.forms().Write(ctx, role, b, keys); !errors.Is(err, ErrMoved) {
			return err
		}
	}
	return err
}

func (d *Desk) fleet(ctx context.Context, posts []Post, boards map[string]Board) ([]Break, []Break, error) {
	var notes, breaks []Break
	pointed := map[string]bool{}
	for _, p := range posts {
		index, err := d.pointer(ctx, p.Form)
		if err != nil || index == "" {
			if err != nil {
				notes = append(notes, Break{"index_behind", p.Form, err.Error()})
			}
			continue
		}
		pointed[index] = true
		differs, err := d.index(ctx, index, p.Form, nil, true, false)
		if err != nil {
			notes = append(notes, Break{"index_behind", index, err.Error()})
			continue
		}
		if len(differs) > 0 {
			notes = append(notes, Break{"index_behind", index, fmt.Sprintf("%s: %s", p.Name, strings.Join(differs, " "))})
		}
		b, err := d.forms().Read(ctx, index)
		if err != nil {
			return nil, nil, err
		}
		breaks = append(breaks, d.Spec.Check(World{index: b.Keys}, nil).Breaks...)
	}
	indexes, err := d.forms().Named(ctx, indexNamed)
	if err != nil {
		return nil, nil, err
	}
	for _, l := range indexes {
		if !pointed[l.Form] {
			notes = append(notes, Break{"second_index", l.Form, l.Name + ": its role does not point to it"})
		}
	}
	texts, err := d.forms().Named(ctx, namedAs+"text")
	if err != nil {
		return nil, nil, err
	}
	used := map[string]bool{}
	for _, b := range boards {
		for _, form := range d.linked(b.Keys, true) {
			used[form] = true
		}
	}
	for _, l := range texts {
		if !used[l.Form] {
			notes = append(notes, Break{"loose_text", l.Form, "no issue names this text"})
		}
	}
	return notes, breaks, nil
}
