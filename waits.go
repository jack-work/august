package august

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	tellingLasts = 2 * time.Minute
	leftToOthers = time.Minute
	breath       = 300 * time.Millisecond
)

type Delivery struct {
	Issue string `json:"issue"`
	Told  bool   `json:"told"`
	To    string `json:"to,omitempty"`
	Name  string `json:"name"`
	Why   string `json:"why,omitempty"`
}

func (d *Desk) MakeWaits(ctx context.Context, person, behind string) (IndexReport, error) {
	_, posts, err := d.who(ctx)
	if err != nil {
		return IndexReport{}, err
	}
	role, err := roleNamed(posts, behind)
	if err != nil {
		return IndexReport{}, err
	}
	listed, err := d.forms().Named(ctx, waitsNamed+person)
	if err != nil {
		return IndexReport{}, err
	}
	for _, l := range listed {
		if l.Name == waitsNamed+person {
			return IndexReport{}, fmt.Errorf("%w: %s has a list already, %s", ErrInput, person, l.Form)
		}
	}
	form, err := d.forms().Mint(ctx, object{"name": waitsNamed + person, d.Spec.WaitsKey: object{
		"spec": d.Spec.Version, "person": person, "behind": role.object(), "since": d.Now().UTC().Format(time.RFC3339),
	}})
	if err != nil {
		return IndexReport{}, err
	}
	return d.waits(ctx, form, nil, true, true)
}

func (d *Desk) allWaits(ctx context.Context, write bool) ([]IndexReport, error) {
	listed, err := d.forms().Named(ctx, waitsNamed)
	var out []IndexReport
	for _, l := range listed {
		one, err := d.waits(ctx, l.Form, nil, true, write)
		if err != nil {
			return out, fmt.Errorf("%s: %w", l.Name, err)
		}
		out = append(out, one)
	}
	return out, err
}

func (d *Desk) waits(ctx context.Context, list string, forms []string, whole, write bool) (IndexReport, error) {
	_, posts, err := d.who(ctx)
	if err != nil {
		return IndexReport{}, err
	}
	for range tries {
		board, err := d.forms().Read(ctx, list)
		if err != nil {
			return IndexReport{}, err
		}
		if whole {
			if forms, err = d.issues(ctx); err != nil {
				return IndexReport{}, err
			}
		}
		keys := copied(World{"": board.Keys})[""]
		held := asObject(keys[d.Spec.WaitsKey])
		if held == nil {
			return IndexReport{}, fmt.Errorf("%s holds no list", list)
		}
		since, ok := clock(held["since"])
		if !ok {
			return IndexReport{}, fmt.Errorf("%s does not say since when it is kept", list)
		}
		old := object{"questions": asObject(held["questions"]), "closed": asObject(held["closed"])}
		next := object{"questions": object{}, "closed": object{}}
		if !whole {
			for name := range next {
				for id, one := range asObject(old[name]) {
					if form, _, _ := strings.Cut(text(asObject(one)["issue"]), "#"); !slices.Contains(forms, form) {
						asObject(next[name])[id] = one
					}
				}
			}
		}
		for _, form := range forms {
			if err := d.waiting(ctx, form, text(held["person"]), since, posts, next); err != nil {
				return IndexReport{}, err
			}
		}
		next = copied(World{"": next})[""]
		report := IndexReport{Form: list, Owner: Role{Name: "waits for " + text(held["person"])}, Issues: len(asObject(next["questions"]))}
		for name := range next {
			report.Differs = append(report.Differs, differing(asObject(old[name]), asObject(next[name]), func(any) bool { return false })...)
			held[name] = next[name]
			if len(asObject(next[name])) == 0 {
				delete(held, name)
			}
		}
		slices.Sort(report.Differs)
		if !write || reflect.DeepEqual(keys, board.Keys) {
			return report, nil
		}
		if err = d.forms().Write(ctx, list, board, keys); !errors.Is(err, ErrMoved) {
			return report, err
		}
	}
	return IndexReport{}, fmt.Errorf("%w, %d times in a row", ErrMoved, tries)
}

func (d *Desk) waiting(ctx context.Context, form, person string, since time.Time, posts []Post, next object) error {
	boards := map[string]Board{}
	b, err := d.fetch(ctx, form, boards)
	if errors.Is(err, ErrNoForm) {
		return nil
	} else if err != nil {
		return err
	}
	copied, loose, err := d.isCopy(ctx, form, b.Keys, boards)
	if err != nil || copied && !loose {
		return err
	}
	for id, one := range d.entries(ctx, form, b.Keys, object{}, loose, d.Now()) {
		body, ref := one.body, form+"#"+id
		if body["type"] != "question" || !strings.EqualFold(text(body["answerer"]), person) {
			continue
		}
		beside, err := d.besideOf(ctx, b.Keys, form, id, boards)
		if err != nil {
			return err
		}
		if body["state"] == "closed" {
			if text(asObject(beside["delivered"])["of"]) == endOf(body) {
				continue
			}
			log, err := d.forms().History(ctx, form)
			if err != nil || len(log) == 0 {
				continue
			}
			if at := d.closedAt(log, id, d.Now()); !at.Before(since) {
				asObject(next["closed"])[id] = object{"issue": ref, "at": at.Format(time.RFC3339)}
			}
			continue
		}
		entry := object{"issue": ref, "title": body["title"], "at": asObject(body["asked"])["at"], "priority": body["priority"], "asker": hearer(body, beside, posts)}
		for key, value := range map[string]any{"options": body["options"], "about": beside["about"], "short": beside["short"], "broken": one.entry["broken"]} {
			if value != nil {
				entry[key] = value
			}
		}
		asObject(next["questions"])[id] = entry
	}
	return nil
}

func (d *Desk) besideOf(ctx context.Context, keys object, form, id string, boards map[string]Board) (object, error) {
	root := asObject(keys[d.Spec.FormKey])
	n := &node{ref: form + "#" + id}
	w := World{form: keys}
	if up, _, _ := strings.Cut(text(root["parent"]), "#"); text(root["id"]) == id && formShape.MatchString(up) {
		above, seen := boards[up]
		if !seen {
			var err error
			if above, err = d.forms().Read(ctx, up); err != nil && !errors.Is(err, ErrNoForm) {
				return nil, err
			}
		}
		n.parent, w[up] = text(root["parent"]), above.Keys
	}
	return w.beside(d.Spec, n), nil
}

func hearer(body, beside object, posts []Post) object {
	if single := asObject(beside["owner"]); single != nil {
		return object{"name": single["name"], "figaro": single["figaro"]}
	}
	owner := asObject(body["owner"])
	name := owner["name"]
	for _, p := range posts {
		if p.Form == owner["form"] {
			name = p.Name
		}
	}
	return object{"name": name, "role": owner["form"]}
}

func endOf(body object) string {
	raw, _ := json.Marshal(body["close"])
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])[:12]
}

func (d *Desk) Deliver(ctx context.Context, ref string) (Delivery, error) {
	v, err := d.Show(ctx, ref)
	if err != nil {
		return Delivery{}, err
	}
	out := Delivery{Issue: v.Ref}
	if v.Issue["type"] != "question" || v.Issue["state"] != "closed" {
		return out, fmt.Errorf("%w: %s is no question that was answered", ErrInput, v.Ref)
	}
	_, posts, err := d.who(ctx)
	if err != nil {
		return out, err
	}
	who := hearer(v.Issue, v.Beside, posts)
	out.Name, out.To = text(who["name"]), text(who["figaro"])
	for _, p := range posts {
		if p.Form == who["role"] {
			out.To = p.Holder
		}
	}
	end := endOf(v.Issue)
	if mark := asObject(v.Beside["delivered"]); text(mark["of"]) == end {
		out.Told, out.To, out.Why = true, text(mark["to"]), "it was told before"
		return out, nil
	}
	if out.To != "" {
		_, there, err := d.forms().Figaro(ctx, out.To)
		if err != nil {
			return out, err
		}
		if !there {
			out.To = ""
		}
	}
	if out.To == "" {
		out.Why = "nobody is there to hear it; it waits"
		return out, nil
	}
	mark := func() object {
		return object{"to": out.To, "at": d.Now().UTC().Format(time.RFC3339), "of": end}
	}
	free := false
	if err := d.markIt(ctx, v.Ref, end, func(beside object) bool {
		free = false
		at, _ := clock(asObject(beside["telling"])["at"])
		if text(asObject(beside["telling"])["of"]) == end && d.Now().Sub(at) < tellingLasts || text(asObject(beside["delivered"])["of"]) == end {
			return false
		}
		free, beside["telling"] = true, mark()
		return true
	}); err != nil {
		return out, err
	}
	if !free {
		out.Why = "another is telling it now"
		return out, nil
	}
	if text(asObject(asObject(v.Issue["close"])["by"])["figaro"]) != out.To {
		if err := d.forms().Tell(ctx, out.To, d.sentence(v)); err != nil {
			return out, errors.Join(err, d.markIt(ctx, v.Ref, end, func(beside object) bool { delete(beside, "telling"); return true }))
		}
	}
	out.Told = true
	for range tries {
		if err = d.markIt(ctx, v.Ref, end, func(beside object) bool {
			delete(beside, "telling")
			beside["delivered"] = mark()
			return true
		}); err == nil || errors.Is(err, ErrMoved) || ctx.Err() != nil {
			break
		}
		time.Sleep(breath)
	}
	return out, err
}

func (d *Desk) markIt(ctx context.Context, ref, end string, set func(object) bool) error {
	form, id, _ := strings.Cut(ref, "#")
	for range tries {
		b, err := d.forms().Read(ctx, form)
		if err != nil {
			return err
		}
		w := copied(World{form: b.Keys})
		beside, err := d.besideOf(ctx, w[form], form, id, map[string]Board{})
		if err != nil {
			return err
		}
		body := d.issuesOn(w[form])[id]
		if body["state"] != "closed" || endOf(body) != end {
			return fmt.Errorf("%w: %s was changed while its answer was told", ErrMoved, ref)
		}
		beside = maps.Clone(beside)
		if beside == nil {
			beside = object{}
		}
		if !set(beside) {
			return nil
		}
		(&draft{Desk: d, world: w}).setBeside(form, id, beside)
		if err = d.forms().Write(ctx, form, b, w[form]); !errors.Is(err, ErrMoved) {
			return err
		}
	}
	return fmt.Errorf("%w, %d times in a row", ErrMoved, tries)
}

func (d *Desk) sentence(v View) string {
	closing := asObject(v.Issue["close"])
	proof := asObject(closing["proof"])
	value, isText := proof["value"].(string)
	if !isText {
		value = cmp.Or(v.Texts[text(asObject(proof["value"])["blob"])], "see august show")
	}
	by := text(asObject(closing["by"])["person"])
	if by == "" {
		by = cmp.Or(text(asObject(asObject(closing["by"])["role"])["name"]), text(asObject(closing["by"])["figaro"]))
	}
	how := "answered by " + by
	if proof["kind"] != "answer" {
		how = fmt.Sprintf("closed without an answer (%v) by %s", closing["result"], by)
	}
	if where := text(proof["where"]); where != "" {
		how += ", " + where
	}
	said := quoted(value)
	if option := text(proof["option"]); option != "" && option != value {
		said = option + ". " + said
	}
	return strings.Join(strings.Fields(fmt.Sprintf("%s %s: %s: %s", v.Ref, quoted(text(v.Issue["title"])), how, said)), " ")
}

func quoted(said string) string { return `"` + said + `"` }

func oneLine(said, otherwise string, most int) string {
	said = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, said))
	for len(said) > most {
		_, size := utf8.DecodeLastRuneInString(said)
		said = said[:len(said)-size]
	}
	return cmp.Or(said, otherwise)
}
