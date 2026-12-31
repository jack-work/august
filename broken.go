package august

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	mostMarks = 8
	newest    = int(^uint(0) >> 1)
)

var besideTheEntry = []string{"text", "text" + blobSuffix, "subject", "options", "comments", "praxis", "carried"}

type Broken struct {
	Ref    string
	Breaks []Break
}

func (b *Broken) Error() string {
	return fmt.Sprintf("%s does not read as an issue, its form breaks the spec%s", b.Ref, eachLine(b.Breaks))
}

func eachLine(breaks []Break) string {
	var out strings.Builder
	for _, b := range breaks {
		fmt.Fprintf(&out, "\n  %s at %s: %s", b.Rule, b.At, b.Say)
	}
	return out.String()
}

func (s *Spec) breaksOn(form string, keys object) map[string][]Break {
	out := map[string][]Break{}
	root := form + "#" + text(asObject(keys[s.FormKey])["id"])
	c := s.examine(World{form: keys}, nil)
	c.unnamed()
	for _, b := range c.report.Breaks {
		at := b.At
		if at == form {
			at = root
		}
		b.At = strings.TrimSuffix(b.At, "#")
		out[at] = append(out[at], b)
	}
	return out
}

func (s *Spec) spares(b Break) bool {
	field, _, _ := strings.Cut(b.Field, ".")
	known := slices.ContainsFunc(s.Shapes["issue"], func(f Field) bool { return f.Name == field })
	return b.Rule == "too_long" || b.Rule == "lost_link" || field != "" && (!known || slices.Contains(besideTheEntry, field))
}

func (s *Spec) sparesAll(breaks []Break) bool {
	return !slices.ContainsFunc(breaks, func(b Break) bool { return !s.spares(b) })
}

func (s *Spec) fits(entry object) bool {
	c := &checker{spec: s, missing: map[string]bool{}}
	c.shape("", "", "entry", copied(World{"": entry})[""], nil)
	return len(c.report.Breaks) == 0
}

func (s *Spec) marks(breaks []Break) []any {
	var out []string
	for _, b := range breaks {
		mark := strings.TrimSpace(b.Rule + " " + strings.Map(printable, b.Field))
		for len(mark) > s.Limits.Title {
			_, size := utf8.DecodeLastRuneInString(mark)
			mark = mark[:len(mark)-size]
		}
		out = append(out, mark)
	}
	slices.Sort(out)
	out = slices.Compact(out)
	return listed(out[:min(len(out), mostMarks)])
}

func printable(r rune) rune {
	if r < ' ' || r >= 0x7f && r < 0xa0 {
		return -1
	}
	return r
}

const unreadable = "broken"

func (c *checker) breaksAt(ref string) []Break {
	form, _, _ := strings.Cut(ref, "#")
	root := form + "#" + text(asObject(c.world[form][c.spec.FormKey])["id"])
	var out []Break
	for _, b := range c.report.Breaks {
		if b.At == ref || b.At == form && ref == root {
			out = append(out, b)
		}
	}
	return out
}

func (c *checker) unnamed() {
	for _, form := range sorted(c.world) {
		body := asObject(c.world[form][c.spec.FormKey])
		if _, named := c.world[form]["name"]; !named && body != nil {
			c.addField("wrong_key", form+"#"+text(body["id"]), "id", "the form has lost its name, and that is how an issue is found")
		}
	}
}

type owned struct {
	owner string
	entry object
	body  object
}

func (d *Desk) entries(ctx context.Context, form string, keys, old object, loose bool, now time.Time) map[string]owned {
	faults := d.Spec.breaksOn(form, keys)
	root := asObject(keys[d.Spec.FormKey])
	first := form + "#" + text(root["id"])
	if loose {
		faults[first] = append(faults[first], Break{Rule: "lost_link", Field: "parent"})
	}
	var log []Writing
	history := func() []Writing {
		if log == nil {
			log, _ = d.forms().History(ctx, form)
		}
		return log
	}
	out := map[string]owned{}
	keep := func(id string, keys, body object, until int) {
		if idShape.MatchString(id) {
			closedAt := func() time.Time { return d.closedAt(history()[:min(until, len(history()))], id, now) }
			out[id] = owned{text(asObject(body["owner"])["form"]), d.entry(form, id, keys, body, asObject(old[id]), closedAt), body}
		}
	}
	bodies := d.issuesOn(keys)
	rootFaults, rootSpared := faults[first], d.Spec.sparesAll(faults[first])
	broken := map[string][]Break{}
	for id, body := range bodies {
		found := faults[form+"#"+id]
		if d.Spec.sparesAll(found) {
			keep(id, keys, body, newest)
			if len(found) == 0 && rootSpared {
				continue
			}
			if d.Spec.fits(out[id].entry) {
				if len(found) > 0 {
					out[id].entry["broken"] = d.Spec.marks(found)
				}
				continue
			}
			delete(out, id)
		}
		if idShape.MatchString(id) {
			broken[id] = append(found, rootFaults...)
		}
	}
	children, vanished := asObject(root["children"]), !rootSpared
	for i := newest; vanished || len(broken) > 0; i-- {
		if i = min(i, len(history())-1); i < 0 {
			break
		}
		was := log[i].Keys
		then := d.Spec.breaksOn(form, was)
		firstThen := text(asObject(was[d.Spec.FormKey])["id"])
		before := d.issuesOn(was)
		if len(before) == 0 || !d.Spec.sparesAll(then[form+"#"+firstThen]) {
			continue
		}
		for id, body := range before {
			found, there := broken[id]
			if !there && vanished && out[id].entry == nil && text(asObject(children[id])["form"]) == "" {
				found = rootFaults
			}
			if len(found) == 0 || !d.Spec.sparesAll(then[form+"#"+id]) {
				continue
			}
			if keep(id, was, body, i+1); !d.Spec.fits(out[id].entry) {
				delete(out, id)
				continue
			}
			stands := bodies[id]
			if id == firstThen {
				stands = root
			}
			d.mark(out[id].entry, stands, found)
			delete(broken, id)
		}
		vanished = false
	}
	for id, found := range broken {
		if last := asObject(old[id]); last != nil {
			out[id] = owned{entry: maps.Clone(last)}
			d.mark(out[id].entry, bodies[id], found)
		}
	}
	return out
}

func (d *Desk) mark(entry, body object, found []Break) {
	entry["broken"] = d.Spec.marks(found)
	if said := len(asObject(body["comments"])); said > 0 {
		entry["comments"] = said
	}
}

func (d *Desk) unread(world World, ref string, err error) error {
	form, _, _ := strings.Cut(ref, "#")
	if !errors.Is(err, ErrNoIssue) || world[form] == nil {
		return err
	}
	var breaks []Break
	found := d.Spec.breaksOn(form, world[form])
	for _, at := range slices.Sorted(maps.Keys(found)) {
		breaks = append(breaks, found[at]...)
	}
	if len(breaks) == 0 {
		return err
	}
	return &Broken{ref, breaks}
}
