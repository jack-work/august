package august

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"time"
)

type Order struct {
	Parent    string   `json:"-"`
	Key       string   `json:"key"`
	Type      string   `json:"type"`
	Title     string   `json:"title"`
	Text      string   `json:"text"`
	Owner     string   `json:"owner"`
	Priority  string   `json:"priority"`
	For       string   `json:"for"`
	Subject   string   `json:"subject"`
	Answerer  string   `json:"answerer"`
	Options   []string `json:"options"`
	After     []string `json:"after"`
	NotBefore string   `json:"not_before"`
	Beside    bool     `json:"beside"`
	Own       bool     `json:"own"`
	About     string   `json:"about"`
	Short     string   `json:"short"`
}

type Closing struct {
	Result       string
	Proof        string
	Value        string
	Where        string
	Option       string
	SupersededBy string
	Verdict      string
	Comment      string
}

type Edit struct {
	Fields  map[string]any
	Remove  []string
	Text    *string
	Owner   string
	About   *string
	Short   *string
	Comment string
}

func (d *Desk) New(ctx context.Context, o Order) (string, error) {
	refs := slices.Clone(o.After)
	if o.Parent != "" {
		refs = append(refs, o.Parent)
	}
	return d.change(ctx, refs, func(dr *draft) (string, error) {
		o := o
		if o.Owner == "" && o.Parent == "" && len(dr.actor.Held) == 0 && dr.actor.Figaro != "" {
			o.Owner = Me
		}
		body, err := dr.born(o)
		if err != nil {
			return "", err
		}
		id := body["id"].(string)
		if err := dr.straighten(body); err != nil {
			return "", err
		}
		if o.Parent == "" {
			if body["owner"] == nil {
				return "", fmt.Errorf("%w: say which role owns it, --owner", ErrInput)
			}
			body["spec"] = dr.Spec.Version
			at := dr.mint(object{"name": namedAs + id, dr.Spec.FormKey: body}) + "#" + id
			return at, dr.beside(at, o.Owner, &o.About, &o.Short)
		}
		parent, at, err := dr.parent(o.Parent)
		if err != nil {
			return "", err
		}
		return dr.place(parent, at, body, o)
	})
}

type Finding struct {
	Proof   string
	Value   string
	Where   string
	InOrder bool
}

func (d *Desk) Praxis(ctx context.Context, ref string, f Finding, items []Order) (string, error) {
	refs, keys := []string{ref}, map[string]int{}
	for i, o := range items {
		if o.Key != "" {
			if _, twice := keys[o.Key]; twice {
				return "", fmt.Errorf("%w: two items have the key %s", ErrInput, o.Key)
			}
			keys[o.Key] = i
		}
	}
	for _, o := range items {
		for _, to := range o.After {
			if _, sibling := keys[to]; !sibling {
				refs = append(refs, to)
			}
		}
	}
	return d.change(ctx, refs, func(dr *draft) (string, error) {
		parent, at, err := dr.parent(ref)
		if err != nil {
			return "", err
		}
		form, _, _ := strings.Cut(at, "#")
		bodies, made := make([]object, len(items)), make([]any, len(items))
		for i, o := range items {
			o.Parent, o.After = at, nil
			if bodies[i], err = dr.born(o); err != nil {
				return "", err
			}
			made[i] = bodies[i]["id"]
		}
		for i, o := range items {
			var first, outside []string
			for _, to := range o.After {
				if sibling, ok := keys[to]; ok {
					first = append(first, form+"#"+text(made[sibling]))
				} else {
					outside = append(outside, to)
				}
			}
			if f.InOrder && i > 0 {
				first = append(first, form+"#"+text(made[i-1]))
			}
			fields := object{"after": listed(outside)}
			if err := dr.straighten(fields); err != nil {
				return "", err
			}
			if after := append(fields["after"].([]any), listed(first)...); len(after) > 0 {
				bodies[i]["after"] = after
			}
			if _, err := dr.place(parent, at, bodies[i], o); err != nil {
				return "", err
			}
		}
		evidence := object{"kind": f.Proof, "value": dr.text(f.Value)}
		if f.Where != "" {
			evidence["where"] = f.Where
		}
		within(parent, "praxis")[dr.id()] = object{"by": dr.actor.object(), "at": dr.moment(), "evidence": evidence, "made": made}
		return at, nil
	})
}

func (d *draft) parent(ref string) (object, string, error) {
	parent, at, err := d.Spec.locate(d.world, ref)
	if err != nil {
		return nil, "", err
	}
	form, _, _ := strings.Cut(at, "#")
	if text(asObject(d.world[form][d.Spec.FormKey])["id"]) != text(parent["id"]) {
		return nil, "", fmt.Errorf("%w: %s is an inline item and has no children: move it out first (august move-out)", ErrInput, at)
	}
	return parent, at, nil
}

func (d *draft) place(parent object, at string, body object, o Order) (string, error) {
	id := text(body["id"])
	if body["owner"] == nil {
		body["owner"] = parent["owner"]
	}
	body["blocks"] = !o.Beside
	children := within(parent, "children")
	if !o.Own && d.fitsInline(children, body) {
		children[id] = body
		form, _, _ := strings.Cut(at, "#")
		return form + "#" + id, d.inherit(at, form+"#"+id, o)
	}
	body["spec"], body["parent"] = d.Spec.Version, at
	own := d.mint(object{"name": namedAs + id, d.Spec.FormKey: body})
	children[id] = object{"form": own}
	return own + "#" + id, d.inherit(at, own+"#"+id, o)
}

func (d *draft) born(o Order) (object, error) {
	owner, err := d.ownerOf(o)
	if err != nil {
		return nil, err
	}
	asked := object{"by": d.actor.object(), "at": d.moment()}
	body := object{
		"id": d.id(), "type": cmp.Or(o.Type, "work"), "title": o.Title, "text": d.text(o.Text),
		"asked": asked, "priority": cmp.Or(o.Priority, "next"), "state": "new",
	}
	if owner.Form != "" {
		body["owner"] = owner.object()
	}
	for key, value := range map[string]string{"subject": o.Subject, "answerer": o.Answerer, "not_before": o.NotBefore} {
		if value != "" {
			body[key] = value
		}
	}
	if o.For != "" {
		asked["for"] = o.For
	}
	if len(o.Options) > 0 {
		body["options"] = listed(o.Options)
	}
	if len(o.After) > 0 {
		body["after"] = listed(o.After)
	}
	return body, nil
}

func (d *draft) text(said string) any {
	if len(said) <= d.Spec.Limits.Text {
		return said
	}
	sum := sha256.Sum256([]byte(said))
	form := d.mint(object{"name": namedAs + "text", d.Spec.BlobKey: object{"spec": d.Spec.Version, "text": said}})
	return object{"blob": form, "sha256": hex.EncodeToString(sum[:]), "bytes": len(said)}
}

func (d *draft) fitsInline(children, body object) bool {
	total := encodedSize(body)
	if total > d.Spec.Limits.Inline {
		return false
	}
	for _, child := range children {
		if asObject(child)["form"] == nil {
			total += encodedSize(child)
		}
	}
	return total <= d.Spec.Limits.InlineTotal
}

func (d *draft) straighten(fields object) error {
	after, _ := fields["after"].([]any)
	for i, ref := range after {
		_, at, err := d.Spec.locate(d.world, text(ref))
		if err != nil {
			return err
		}
		after[i] = at
	}
	return nil
}

func (d *draft) say(body object, said string) {
	if said != "" {
		within(body, "comments")[d.id()] = object{"by": d.actor.object(), "at": d.moment(), "text": d.text(said)}
	}
}

func (d *Desk) act(ctx context.Context, ref string, others []string, do func(*draft, object) error) (string, error) {
	edit := func(dr *draft) (string, error) {
		body, at, err := dr.Spec.locate(dr.world, ref)
		if err != nil {
			return "", err
		}
		dr.at = at
		if err := do(dr, body); err != nil {
			return "", err
		}
		if dr.outgrown(at, body) {
			return "", errOutgrown
		}
		return at, nil
	}
	refs := append([]string{ref}, others...)
	at, err := d.change(ctx, refs, edit)
	if !errors.Is(err, errOutgrown) {
		return at, err
	}
	if _, err := d.MoveOut(ctx, ref); err != nil && !errors.Is(err, errOwnForm) {
		return "", err
	}
	return d.change(ctx, refs, edit)
}

var (
	errOutgrown = errors.New("the item is too big for its parent now")
	errOwnForm  = fmt.Errorf("%w: it has a form of its own", ErrInput)
)

func (d *draft) outgrown(at string, body object) bool {
	form, id, _ := strings.Cut(at, "#")
	parent := asObject(d.world[form][d.Spec.FormKey])
	if parent["id"] == id {
		return false
	}
	others := maps.Clone(asObject(parent["children"]))
	delete(others, id)
	return !d.fitsInline(others, body)
}

func (d *Desk) Claim(ctx context.Context, ref string, hours int) (string, error) {
	if hours == 0 {
		hours = d.Spec.Limits.ClaimHours
	}
	return d.act(ctx, ref, nil, func(dr *draft, body object) error {
		if body["state"] == "review" {
			return fmt.Errorf("%w: it waits for a reader: august close passes it, august send-back returns it to its holder", ErrInput)
		}
		body["state"] = "claimed"
		until := dr.now.Add(time.Duration(hours) * time.Hour)
		body["claim"] = object{"by": dr.actor.object(), "until": until.Format(time.RFC3339)}
		return nil
	})
}

func (d *Desk) GiveUp(ctx context.Context, ref, comment string) (string, error) {
	return d.act(ctx, ref, nil, func(dr *draft, body object) error {
		if body["state"] != "claimed" && body["state"] != "review" {
			return fmt.Errorf("%w: it is %s, not claimed", ErrInput, body["state"])
		}
		body["state"] = "new"
		delete(body, "claim")
		delete(body, "offered")
		dr.say(body, comment)
		return nil
	})
}

func (d *Desk) Review(ctx context.Context, ref, proof, value, comment string) (string, error) {
	return d.act(ctx, ref, nil, func(dr *draft, body object) error {
		body["state"] = "review"
		body["offered"] = object{"kind": proof, "value": dr.text(value)}
		dr.say(body, comment)
		return nil
	})
}

func (d *Desk) SendBack(ctx context.Context, ref, why string) (string, error) {
	return d.act(ctx, ref, nil, func(dr *draft, body object) error {
		if body["state"] != "review" {
			return fmt.Errorf("%w: it is %s, not in review", ErrInput, body["state"])
		}
		body["state"] = "claimed"
		until := dr.now.Add(time.Duration(d.Spec.Limits.ClaimHours) * time.Hour)
		within(body, "claim")["until"] = until.Format(time.RFC3339)
		delete(body, "offered")
		dr.say(body, why)
		return nil
	})
}

func (d *Desk) Comment(ctx context.Context, ref, said string) (string, error) {
	return d.act(ctx, ref, nil, func(dr *draft, body object) error {
		if strings.TrimSpace(said) == "" {
			return fmt.Errorf("%w: a comment says something", ErrInput)
		}
		dr.say(body, said)
		return nil
	})
}

func (d *Desk) Close(ctx context.Context, ref string, c Closing) (string, error) {
	var others []string
	if c.SupersededBy != "" {
		others = append(others, c.SupersededBy)
	}
	return d.act(ctx, ref, others, func(dr *draft, body object) error {
		if body["state"] == "closed" {
			return fmt.Errorf("%w: it is closed already", ErrInput)
		}
		read := body["state"] == "review" && c.Result == "done"
		proof := object{"kind": c.Proof, "value": dr.text(c.Value)}
		if c.Proof == "" {
			if !read {
				return fmt.Errorf("%w: say what proves it, --proof", ErrInput)
			}
			proof = maps.Clone(asObject(body["offered"]))
		}
		if c.Where != "" {
			proof["where"] = c.Where
		}
		if c.Option != "" {
			proof["option"] = c.Option
		}
		closing := object{"by": dr.actor.object(), "result": c.Result, "proof": proof}
		if c.SupersededBy != "" {
			_, at, err := dr.Spec.locate(dr.world, c.SupersededBy)
			if err != nil {
				return err
			}
			closing["superseded_by"] = at
		}
		if read {
			closing["work_by"] = asObject(body["claim"])["by"]
		}
		body["state"], body["close"] = "closed", closing
		delete(body, "claim")
		delete(body, "offered")
		if c.Verdict != "" {
			body["verdict"] = c.Verdict
		}
		dr.say(body, c.Comment)
		return nil
	})
}

func (d *Desk) Reopen(ctx context.Context, ref, why string) (string, error) {
	return d.act(ctx, ref, nil, func(dr *draft, body object) error {
		if body["state"] != "closed" {
			return fmt.Errorf("%w: it is %s, not closed", ErrInput, body["state"])
		}
		body["state"] = "new"
		delete(body, "close")
		delete(body, "verdict")
		dr.say(body, why)
		return nil
	})
}

func (d *Desk) Edit(ctx context.Context, ref string, e Edit) (string, error) {
	var others []string
	after, _ := e.Fields["after"].([]any)
	for _, to := range after {
		others = append(others, text(to))
	}
	return d.act(ctx, ref, others, func(dr *draft, body object) error {
		fields := maps.Clone(e.Fields)
		if fields == nil {
			fields = object{}
		}
		if after != nil {
			fields["after"] = slices.Clone(after)
		}
		if e.Text != nil {
			fields["text"] = dr.text(*e.Text)
		}
		if e.Owner != "" {
			owner, err := dr.ownerOf(Order{Owner: e.Owner})
			if err != nil {
				return err
			}
			fields["owner"] = owner.object()
		}
		if err := dr.beside(dr.at, e.Owner, e.About, e.Short); err != nil {
			return err
		}
		if err := dr.straighten(fields); err != nil {
			return err
		}
		maps.Copy(body, fields)
		for _, name := range e.Remove {
			delete(body, name)
		}
		dr.say(body, e.Comment)
		return nil
	})
}

func (d *Desk) MoveOut(ctx context.Context, ref string) (string, error) {
	return d.change(ctx, []string{ref}, func(dr *draft) (string, error) {
		body, at, err := dr.Spec.locate(dr.world, ref)
		if err != nil {
			return "", err
		}
		form, id, _ := strings.Cut(at, "#")
		parent := asObject(dr.world[form][dr.Spec.FormKey])
		if parent["id"] == id {
			return "", fmt.Errorf("%s: %w", at, errOwnForm)
		}
		moved := maps.Clone(body)
		moved["spec"], moved["parent"] = dr.Spec.Version, form+"#"+text(parent["id"])
		own := dr.mint(object{"name": namedAs + id, dr.Spec.FormKey: moved})
		within(parent, "children")[id] = object{"form": own}
		if all := asObject(dr.world[form][dr.Spec.BesideKey]); all[id] != nil {
			dr.world[own][dr.Spec.BesideKey] = object{id: all[id]}
			delete(all, id)
		}
		return own + "#" + id, nil
	})
}

type Moved struct {
	Ref        string
	From       string
	FromIsFree bool
}

func (d *Desk) Move(ctx context.Context, ref, under string) (Moved, error) {
	at, err := d.ownForm(ctx, ref)
	if err != nil {
		return Moved{}, err
	}
	above, err := d.ownForm(ctx, under)
	if err != nil {
		return Moved{}, err
	}
	var from string
	form, id, _ := strings.Cut(at, "#")
	refs := []string{at, above}
	if log, err := d.forms().History(ctx, form); err == nil {
		for _, w := range log {
			if once := text(asObject(w.Keys[d.Spec.FormKey])["parent"]); once != "" && !slices.Contains(refs, once) {
				refs = append(refs, once)
			}
		}
	}
	_, err = d.change(ctx, refs, func(dr *draft) (string, error) {
		body, _, err := dr.Spec.locate(dr.world, at)
		if err != nil {
			return "", err
		}
		parent, to, err := dr.Spec.locate(dr.world, above)
		if err != nil {
			return "", err
		}
		if to == at {
			return "", fmt.Errorf("%w: an issue does not hang under itself", ErrInput)
		}
		if parent["state"] == "closed" {
			return "", fmt.Errorf("%w: %s is closed", ErrInput, to)
		}
		next, _, _ := strings.Cut(to, "#")
		dr.order = []string{next, form}
		within(parent, "children")[id] = object{"form": form}
		for _, once := range append(slices.Clone(refs[2:]), text(body["parent"])) {
			old, _, _ := strings.Cut(once, "#")
			pointer := asObject(asObject(asObject(dr.world[old][dr.Spec.FormKey])["children"])[id])
			if once != to && pointer["form"] == form {
				pointer["moved"] = true
				dr.order, from = append(dr.order, old), once
			}
		}
		body["parent"] = to
		if body["blocks"] == nil {
			body["blocks"] = false
		}
		return at, nil
	})
	if err != nil || from == "" {
		return Moved{Ref: at}, err
	}
	v, err := d.Show(ctx, from)
	if err != nil {
		return Moved{Ref: at, From: from}, fmt.Errorf("it is moved, and %s, where it was, does not read: %w", from, err)
	}
	return Moved{at, v.Ref, v.Standing != "closed" && len(v.BlockedBy)+len(v.WaitsFor) == 0}, nil
}

func (d *Desk) ownForm(ctx context.Context, ref string) (string, error) {
	at, err := d.MoveOut(ctx, ref)
	if !errors.Is(err, errOwnForm) {
		return at, err
	}
	boards, err := d.load(ctx, []string{ref}, false)
	if err != nil {
		return "", err
	}
	_, at, err = d.Spec.locate(worldOf(boards), ref)
	return at, err
}

func (d *Desk) Repair(ctx context.Context, ref string) (string, error) {
	form, _, err := ParseRef(ref)
	if err != nil {
		return "", err
	}
	return d.change(ctx, []string{form}, func(dr *draft) (string, error) {
		body := asObject(dr.world[form][dr.Spec.FormKey])
		id := text(body["id"])
		if body["parent"] == nil {
			return "", fmt.Errorf("%w: %s names no parent, there is nothing to link", ErrInput, ref)
		}
		parent, at, err := dr.Spec.locate(dr.world, text(body["parent"]))
		if err != nil {
			return "", err
		}
		first, err := dr.first(ctx, form)
		if err != nil {
			return "", fmt.Errorf("what %s was at first does not read, so nobody can say what a repair would lose: %w", form, err)
		}
		dr.firsts = World{form: first}
		children := within(parent, "children")
		item := asObject(children[id])
		copied := asObject(first[dr.Spec.FormKey])
		_, instead, err := dr.Spec.locate(dr.world, at[:strings.IndexByte(at, '#')+1]+id)
		switch {
		case item == nil, reflect.DeepEqual(item, asItem(copied)):
			children[id] = object{"form": form}
		case item["form"] == form, retired(body, id):
		case err != nil:
			return "", err
		case reflect.DeepEqual(body, copied):
			dr.retire(body, instead)
			return instead, nil
		default:
			return "", fmt.Errorf("%s was a copy of %s and both went on since: a person has to say which one counts", form, instead)
		}
		return form + "#" + id, nil
	})
}

func (d *draft) retire(body object, instead string) {
	delete(body, "claim")
	delete(body, "offered")
	body["state"] = "closed"
	body["close"] = object{
		"by": d.actor.object(), "result": "superseded", "superseded_by": instead,
		"proof": object{"kind": "reason", "value": "A copy that was left while the item was moved out; the item went on in its place."},
	}
}

func within(body object, name string) object {
	inner := asObject(body[name])
	if inner == nil {
		inner = object{}
		body[name] = inner
	}
	return inner
}

func listed(items []string) []any {
	out := make([]any, len(items))
	for i, item := range items {
		out[i] = item
	}
	return out
}
