package august

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"
)

const (
	Me         = "me"
	waitsNamed = namedAs + "waits "
)

func (w World) beside(s *Spec, n *node) object {
	if n == nil {
		return nil
	}
	form, id, _ := strings.Cut(n.ref, "#")
	if own := asObject(asObject(w[form][s.BesideKey])[id]); own != nil {
		return own
	}
	up, _, _ := strings.Cut(n.parent, "#")
	return asObject(asObject(w[up][s.BesideKey])[id])
}

func (st *step) node() *node {
	if n := st.nodes[st.ref]; n != nil {
		return n
	}
	return &node{ref: st.ref}
}

func (c *checker) besides(old World, form string, actor Actor, now time.Time) {
	was, is := asObject(old[form][c.spec.BesideKey]), asObject(c.world[form][c.spec.BesideKey])
	for _, id := range sorted(is) {
		n := c.nodes[form+"#"+id]
		before := c.oldBody(old, form, id)
		if n == nil || before == nil {
			continue
		}
		st := &step{checker: c, old: old, actor: actor.object(), held: actor.Held, now: now, before: before, after: n.body, ref: n.ref}
		first, next := old.beside(c.spec, n), asObject(is[id])
		if was[id] != nil {
			first = asObject(was[id])
		}
		for _, f := range c.spec.Shapes["beside"] {
			if f.Change == nil || reflect.DeepEqual(first[f.Name], next[f.Name]) {
				continue
			}
			if state := standing(before, now); !slices.Contains(f.Change.In, state) {
				c.addField("fixed_field", n.ref, "beside."+f.Name, "it does not change while %s", state)
			} else if !st.isAny(f.Change.By) {
				c.addField("wrong_party", n.ref, "beside."+f.Name, "it is changed by %s", strings.Join(f.Change.By, ", "))
			}
		}
	}
}

func (c *checker) oldBody(old World, form, id string) object {
	root := asObject(old[form][c.spec.FormKey])
	if text(root["id"]) == id {
		return root
	}
	if item := asObject(asObject(root["children"])[id]); item["form"] == nil {
		return item
	}
	return nil
}

func (d *draft) singleOf(typed string) string {
	switch {
	case typed == Me:
		return d.actor.Figaro
	case ariaShape.MatchString(typed):
		return typed
	}
	return ""
}

func (d *draft) ownerOf(o Order) (Role, error) {
	switch {
	case o.Owner == Me && d.actor.Figaro == "":
		return Role{}, fmt.Errorf("%w: --owner me is for a figaro", ErrInput)
	case d.singleOf(o.Owner) != "" && d.behind.Form == "":
		return Role{}, fmt.Errorf("%w: say which role owns it, --owner; none stands behind a single figaro yet (august index --make --waits <who answers> --behind <role>)", ErrInput)
	case d.singleOf(o.Owner) != "":
		return d.behind, nil
	case o.Owner != "":
		return roleNamed(d.posts, o.Owner)
	case o.Parent == "":
		return d.actor.Role, nil
	}
	return Role{}, nil
}

func (d *draft) beside(at, owner string, about, short *string) error {
	form, id, _ := strings.Cut(at, "#")
	now := object{}
	for key, value := range d.world.beside(d.Spec, &node{ref: at, parent: text(asObject(d.world[form][d.Spec.FormKey])["parent"])}) {
		now[key] = value
	}
	switch single := d.singleOf(owner); {
	case single != "":
		name, err := d.nameOf(single)
		if err != nil {
			return err
		}
		now["owner"] = object{"figaro": single, "name": name}
	case owner != "":
		delete(now, "owner")
	}
	for name, said := range map[string]*string{"about": about, "short": short} {
		if said == nil {
			continue
		}
		delete(now, name)
		if *said != "" {
			now[name] = *said
		}
	}
	d.setBeside(form, id, now)
	return nil
}

func (d *draft) setBeside(form, id string, now object) {
	keys := d.world[form]
	all := asObject(keys[d.Spec.BesideKey])
	switch {
	case len(now) == 0 && all != nil:
		delete(all, id)
		if len(all) == 0 {
			delete(keys, d.Spec.BesideKey)
		}
	case len(now) == 0:
	case all == nil:
		keys[d.Spec.BesideKey] = object{id: now}
	default:
		all[id] = now
	}
}

func (d *draft) inherit(parent, at string, o Order) error {
	owner := o.Owner
	if owner == "" {
		form, _, _ := strings.Cut(parent, "#")
		above := &node{ref: parent, parent: text(asObject(d.world[form][d.Spec.FormKey])["parent"])}
		owner = text(asObject(d.world.beside(d.Spec, above)["owner"])["figaro"])
	}
	return d.beside(at, owner, &o.About, &o.Short)
}

func (d *draft) nameOf(figaro string) (string, error) {
	name, there, err := d.forms().Figaro(d.ctx, figaro)
	if err != nil {
		return "", err
	}
	if !there {
		return "", fmt.Errorf("%w: there is no figaro %s", ErrInput, figaro)
	}
	return oneLine(name, figaro[:8], d.Spec.Limits.Title), nil
}

func (d *Desk) behind(ctx context.Context) (Role, error) {
	listed, err := d.forms().Named(ctx, waitsNamed)
	if err != nil || len(listed) == 0 {
		return Role{}, err
	}
	b, err := d.forms().Read(ctx, listed[0].Form)
	role := asObject(asObject(b.Keys[d.Spec.WaitsKey])["behind"])
	return Role{text(role["form"]), text(role["name"])}, err
}

const shortForm = len("@00000000")

func (d *Desk) Full(ctx context.Context, ref string) (string, error) {
	form, id, named := strings.Cut(ref, "#")
	if len(form) != shortForm || !formShape.MatchString(form) {
		return ref, nil
	}
	full, err := d.Forms.Full(ctx, form)
	if err != nil || !named {
		return full, err
	}
	return full + "#" + id, nil
}

func OnlyOne(form string, fits []string) (string, error) {
	switch len(fits) {
	case 0:
		return form, nil
	case 1:
		return fits[0], nil
	}
	return "", fmt.Errorf("%w: %s begins the names of %d forms, name yours whole", ErrInput, form, len(fits))
}
