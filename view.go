package august

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

type View struct {
	Ref       string            `json:"ref"`
	Standing  string            `json:"standing"`
	RanOut    bool              `json:"claim_ran_out,omitempty"`
	CopyOf    string            `json:"copy_of,omitempty"`
	BlockedBy []string          `json:"blocked_by,omitempty"`
	WaitsFor  []string          `json:"waits_for,omitempty"`
	Urgency   string            `json:"urgency"`
	Issue     map[string]any    `json:"issue"`
	Texts     map[string]string `json:"texts,omitempty"`
	Children  []View            `json:"children,omitempty"`
	Broken    []Break           `json:"broken,omitempty"`
	Beside    map[string]any    `json:"beside,omitempty"`
}

type Filter struct {
	Owner    string
	Standing string
	Answerer string
	Mine     bool
}

type Listing struct {
	Issues []View   `json:"issues"`
	Unread []string `json:"unread,omitempty"`
}

func (d *Desk) Show(ctx context.Context, ref string) (View, error) {
	boards, err := d.load(ctx, []string{ref}, true)
	if err != nil {
		return View{}, err
	}
	w := worldOf(boards)
	_, at, err := d.Spec.locate(w, ref)
	if err != nil {
		return View{}, d.unread(w, ref, err)
	}
	c, now := d.Spec.examine(w, nil), d.Now().UTC()
	c.unnamed()
	v := c.view(c.nodes[at], now)
	for _, child := range c.childrenOf(c.nodes[at]) {
		v.Children = append(v.Children, c.view(child, now))
	}
	v.Texts = d.Spec.texts(w)
	return v, nil
}

func (s *Spec) texts(w World) map[string]string {
	out := map[string]string{}
	for form, keys := range w {
		if said, ok := asObject(keys[s.BlobKey])["text"].(string); ok {
			out[form] = said
		}
	}
	return out
}

func (d *Desk) List(ctx context.Context, f Filter) (Listing, error) {
	var out Listing
	forms, listedFor, err := d.known(ctx)
	if err != nil {
		return out, err
	}
	caller, posts, err := d.who(ctx)
	if err != nil {
		return out, err
	}
	if f.Owner == Me {
		f.Owner = caller.Figaro
	}
	if f.Owner != "" && !formShape.MatchString(f.Owner) && !ariaShape.MatchString(f.Owner) {
		role, err := roleNamed(posts, f.Owner)
		if err != nil {
			return out, err
		}
		f.Owner = role.Form
	}
	boards := map[string]Board{}
	for _, form := range forms {
		if _, err := d.fetch(ctx, form, boards); err != nil && !errors.Is(err, ErrNoForm) {
			out.Unread = append(out.Unread, form)
		}
	}
	c, now := d.Spec.examine(worldOf(boards), rolesOf(posts)), d.Now().UTC()
	c.unnamed()
	views := []View{}
	for _, ref := range sorted(c.nodes) {
		views = append(views, c.view(c.nodes[ref], now))
	}
	for _, form := range sorted(boards) {
		if asObject(boards[form].Keys[d.Spec.FormKey]) == nil {
			views = append(views, View{Ref: form, Standing: unreadable, Issue: object{}, Broken: c.breaksAt(form)})
		}
	}
	for _, v := range views {
		form, _, _ := strings.Cut(v.Ref, "#")
		if f.passes(v, listedFor[form], caller, now) {
			out.Issues = append(out.Issues, v)
		}
	}
	rank := d.Spec.names("priorities")
	slices.SortStableFunc(out.Issues, func(a, b View) int {
		return cmp.Or(
			cmp.Compare(slices.Index(rank, a.Urgency), slices.Index(rank, b.Urgency)),
			askedAt(a.Issue).Compare(askedAt(b.Issue)),
		)
	})
	return out, nil
}

func (f Filter) passes(v View, listedFor string, caller Caller, now time.Time) bool {
	body := v.Issue
	doubtful := func(field string) bool {
		return v.Standing == unreadable && len(body) == 0 || slices.ContainsFunc(v.Broken, func(b Break) bool {
			return b.Rule != "too_long" && (b.Field == field || strings.HasPrefix(b.Field, field+"."))
		})
	}
	owner := text(asObject(body["owner"])["form"])
	if f.Owner != "" && doubtful("owner") {
		owner = cmp.Or(listedFor, f.Owner)
	}
	single := text(asObject(v.Beside["owner"])["figaro"])
	return (f.Owner == "" || owner == f.Owner || single == f.Owner) &&
		(f.Answerer == "" || body["answerer"] == f.Answerer || doubtful("answerer")) &&
		(!f.Mine || isMine(holder(body, now), caller) || doubtful("claim")) &&
		(f.Standing == "all" || v.Standing == unreadable || f.Standing == v.Standing || f.Standing == "open" && v.Standing != "closed")
}

func isMine(by object, caller Caller) bool {
	for _, role := range append(slices.Clone(caller.Roles), Role{}) {
		if answersFor(by, Actor{Role: role, Figaro: caller.Figaro, Person: caller.Person}.object()) {
			return true
		}
	}
	return false
}

func (d *Desk) Validate(ctx context.Context, refs []string) (Report, error) {
	all := len(refs) == 0
	if all {
		forms, err := d.issues(ctx)
		if err != nil {
			return Report{}, err
		}
		refs = forms
	}
	boards, err := d.load(ctx, refs, true)
	if err != nil {
		return Report{}, err
	}
	_, posts, err := d.who(ctx)
	if err != nil {
		return Report{}, err
	}
	now := d.Spec.Check(worldOf(boards), rolesOf(posts))
	for _, ref := range refs {
		form, _, _ := strings.Cut(ref, "#")
		past, byPerson, err := d.past(ctx, form, boards, rolesOf(posts))
		if err != nil {
			now.Unread = append(now.Unread, fmt.Sprintf("history of %s: %v", form, err))
		}
		now.Breaks, now.Notes = append(now.Breaks, past...), append(now.Notes, byPerson...)
	}
	if all {
		notes, breaks, err := d.fleet(ctx, posts, boards)
		if err != nil {
			return now, err
		}
		now.Notes, now.Breaks = append(now.Notes, notes...), append(now.Breaks, breaks...)
	}
	return now, nil
}

type Writing struct {
	Version uint64
	At      time.Time
	By      Caller
	Keys    map[string]any
}

func (d *Desk) past(ctx context.Context, form string, boards map[string]Board, roles Roles) (breaks, notes []Break, err error) {
	log, err := d.forms().History(ctx, form)
	if err != nil {
		return nil, nil, err
	}
	firsts, err := d.firstsOf(ctx, log)
	if err != nil {
		return nil, nil, err
	}
	for i, is := range log {
		before, after := worldOf(boards), worldOf(boards)
		delete(before, form)
		if i > 0 {
			before[form] = log[i-1].Keys
		}
		after[form] = is.Keys
		var worst []Break
		moved := asObject(is.Keys[d.Spec.FormKey])["parent"] != nil
		for n, role := range append(slices.Clone(is.By.Roles), Role{}) {
			var found []Break
			for _, b := range d.Spec.CheckChange(before, after, roles, firsts, Actor{Role: role, Figaro: is.By.Figaro, Person: is.By.Person, Held: is.By.Roles}, is.At).Breaks {
				if d.judgesPast(b.Rule, is) && !(i == 0 && moved && (b.Rule == "no_such_step" || b.Rule == "wrong_name")) {
					b.At = fmt.Sprintf("%s version %d", b.At, is.Version)
					found = append(found, b)
				}
			}
			if n == 0 || len(found) < len(worst) {
				worst = found
			}
		}
		if is.By.Figaro == "" {
			notes = append(notes, worst...)
		} else {
			breaks = append(breaks, worst...)
		}
	}
	return breaks, notes, nil
}

func (d *Desk) firstsOf(ctx context.Context, log []Writing) (World, error) {
	firsts := World{}
	for _, w := range log {
		for _, child := range asObject(asObject(w.Keys[d.Spec.FormKey])["children"]) {
			form := text(asObject(child)["form"])
			if _, known := firsts[form]; form == "" || known {
				continue
			}
			first, err := d.first(ctx, form)
			if err != nil && !errors.Is(err, ErrNoForm) {
				return nil, err
			}
			firsts[form] = first
		}
	}
	return firsts, nil
}

func (d *Desk) first(ctx context.Context, form string) (object, error) {
	log, err := d.forms().History(ctx, form)
	if err != nil {
		return nil, err
	}
	if len(log) == 0 {
		return nil, fmt.Errorf("%s: %w", form, ErrNoForm)
	}
	return log[0].Keys, nil
}

func (d *Desk) judgesPast(rule string, is Writing) bool {
	if is.By.Figaro == "" && rule != "erased" {
		return false
	}
	switch rule {
	case "must_wait":
		return false
	case "claim_term":
		return !is.At.IsZero()
	}
	return slices.ContainsFunc(d.Spec.Checks, func(c Check) bool { return c.Name == rule && c.When == "change" })
}

func (d *Desk) issues(ctx context.Context) ([]string, error) {
	forms, _, err := d.known(ctx)
	return forms, err
}

func (d *Desk) known(ctx context.Context) (forms []string, listedFor map[string]string, err error) {
	listed, err := d.forms().Named(ctx, namedAs)
	if err != nil {
		return nil, nil, err
	}
	named := map[string]bool{}
	for _, l := range listed {
		if isIssue(l) {
			forms, named[l.Form] = append(forms, l.Form), true
		}
	}
	listedFor = map[string]string{}
	for _, l := range listed {
		if !strings.HasPrefix(l.Name, indexNamed) {
			continue
		}
		b, err := d.forms().Read(ctx, l.Form)
		if errors.Is(err, ErrNoForm) {
			continue
		} else if err != nil {
			return nil, nil, err
		}
		index := asObject(b.Keys[d.Spec.IndexKey])
		for _, entry := range asObject(index["issues"]) {
			form, err := d.Full(ctx, text(asObject(entry)["form"]))
			if err != nil {
				return nil, nil, err
			}
			listedFor[form] = text(asObject(index["owner"])["form"])
			if named[form] || !formShape.MatchString(form) {
				continue
			}
			named[form] = true
			if _, err := d.forms().Read(ctx, form); err == nil {
				forms = append(forms, form)
			} else if !errors.Is(err, ErrNoForm) {
				return nil, nil, err
			}
		}
	}
	slices.Sort(forms)
	return forms, listedFor, nil
}

func isIssue(l Listed) bool { return idShape.MatchString(strings.TrimPrefix(l.Name, namedAs)) }

func (c *checker) view(n *node, now time.Time) View {
	v := View{Ref: n.ref, Standing: standing(n.body, now), Issue: n.body, Urgency: c.urgency(n, now, 0), Broken: c.breaksAt(n.ref), Beside: c.world.beside(c.spec, n)}
	if !slices.Contains(c.spec.names("states"), v.Standing) {
		v.Standing = unreadable
	}
	v.RanOut = n.body["state"] == "claimed" && v.Standing == "new"
	if copied, instead := c.isCopy(n); copied {
		v.CopyOf = cmp.Or(instead, "nothing its parent knows")
	}
	if v.Standing == "closed" {
		return v
	}
	for _, child := range c.childrenOf(n) {
		if child.body["blocks"] == true && child.body["state"] != "closed" {
			v.BlockedBy = append(v.BlockedBy, child.ref)
		}
	}
	after, _ := n.body["after"].([]any)
	for _, ref := range after {
		first := c.settled(text(ref))
		if first == nil {
			v.WaitsFor = append(v.WaitsFor, text(ref)+" (not read)")
		} else if first.body["state"] != "closed" {
			v.WaitsFor = append(v.WaitsFor, first.ref)
		}
	}
	if at, ok := clock(n.body["not_before"]); ok && at.After(now) {
		v.WaitsFor = append(v.WaitsFor, text(n.body["not_before"]))
	}
	return v
}

func (c *checker) urgency(n *node, now time.Time, depth int) string {
	own := text(n.body["priority"])
	parent := c.find(n.parent)
	if n.body["blocks"] != true || parent == nil || depth > len(c.nodes) || standing(parent.body, now) == "closed" {
		return own
	}
	rank := c.spec.names("priorities")
	above := c.urgency(parent, now, depth+1)
	if slices.Index(rank, above) < slices.Index(rank, own) {
		return above
	}
	return own
}
