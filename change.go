package august

import (
	"maps"
	"reflect"
	"slices"
	"strings"
	"time"
)

type Actor struct {
	Role   Role
	Figaro string
	Person string
	Held   []Role
}

func (a Actor) object() object {
	out := object{}
	for key, value := range map[string]string{"figaro": a.Figaro, "person": a.Person} {
		if value != "" {
			out[key] = value
		}
	}
	if a.Role.Form != "" {
		out["role"] = a.Role.object()
	}
	return out
}

func (r Role) object() object { return object{"form": r.Form, "name": r.Name} }

type step struct {
	*checker
	old          World
	firsts       World
	actor        object
	held         []Role
	now          time.Time
	before       object
	after        object
	ref          string
	parentHolder object
}

func (s *Spec) CheckChange(before, after World, roles Roles, firsts World, actor Actor, now time.Time) Report {
	c := s.examine(after, roles)
	for _, form := range sorted(before) {
		if after[form] == nil {
			c.add("erased", form, "the form is gone")
		}
	}
	for _, form := range sorted(after) {
		if !reflect.DeepEqual(before[form], after[form]) {
			c.changed(before, firsts, form, actor, now)
		}
	}
	return c.report
}

func (c *checker) changed(old, firsts World, form string, actor Actor, now time.Time) {
	was, is := asObject(old[form][c.spec.FormKey]), asObject(c.world[form][c.spec.FormKey])
	blob := old[form][c.spec.BlobKey]
	switch {
	case blob != nil:
		if !reflect.DeepEqual(blob, c.world[form][c.spec.BlobKey]) {
			c.add("fixed_field", form, "a blob is written once")
		}
	case was != nil && is == nil:
		c.add("erased", form, "the issue is gone")
	case is != nil:
		c.besides(old, form, actor, now)
		st := &step{checker: c, old: old, firsts: firsts, actor: actor.object(), held: actor.Held, now: now, before: was, after: is, ref: form + "#" + text(is["id"])}
		if parent := c.find(text(is["parent"])); parent != nil {
			st.parentHolder = holder(parent.body, now)
		}
		if was != nil && st.copy() {
			return
		}
		st.run()
	}
}

func (st *step) copy() bool {
	n := st.nodes[st.ref]
	copied, instead := st.isCopy(n)
	if !copied {
		return false
	}
	if retired(st.after, text(st.after["id"])) && !retired(st.before, text(st.before["id"])) {
		st.named("close", asObject(st.after["close"])["by"])
		return true
	}
	if instead == "" {
		instead = "no issue there"
	}
	st.add("lost_link", st.ref, "its parent does not point to it but to %s, so nothing is written here (august repair)", instead)
	return true
}

func (st *step) run() {
	if st.before == nil {
		st.birth()
		return
	}
	st.move()
	for _, f := range st.spec.Shapes["issue"] {
		if reflect.DeepEqual(st.before[f.Name], st.after[f.Name]) || st.spec.written(f.Name) {
			continue
		}
		state := standing(st.before, st.now)
		switch {
		case f.Change == nil:
			st.add("fixed_field", st.ref, "%s never changes", f.Name)
		case !slices.Contains(f.Change.In, state):
			st.add("fixed_field", st.ref, "%s does not change while %s", f.Name, state)
		case !st.isAny(f.Change.By):
			st.add("wrong_party", st.ref, "%s is changed by %s", f.Name, strings.Join(f.Change.By, ", "))
		}
	}
	st.handOver()
	if !reflect.DeepEqual(st.before["parent"], st.after["parent"]) {
		st.permit("move")
	}
	st.kept("comments", "comment")
	st.kept("praxis", "praxis")
	st.children()
}

func (st *step) handOver() {
	if reflect.DeepEqual(st.before["owner"], st.after["owner"]) {
		return
	}
	if !st.gone(asObject(st.before["owner"])) || st.is("owner") {
		st.permit("hand over")
		return
	}
	st.permit("take in")
	if !st.saysWhy() {
		st.add("without_why", st.ref, "say in a comment why it goes to another role")
	}
}

func (st *step) birth() {
	if item := st.movedFrom(); item != nil {
		if !reflect.DeepEqual(item, asItem(st.after)) {
			st.add("no_such_step", st.ref, "an item was changed while it was moved out")
		}
		return
	}
	carried := asObject(st.after["carried"])
	switch {
	case carried != nil && (st.after["state"] == "new" || st.after["state"] == "claimed"):
		st.named("carried", carried["by"])
		if st.after["state"] == "claimed" {
			st.within(asObject(st.after["claim"]), st.spec.Limits.CarriedHours)
		}
	case st.after["state"] != "new":
		st.add("no_such_step", st.ref, "an issue is born new")
		fallthrough
	default:
		st.named("asked", asObject(st.after["asked"])["by"])
	}
	st.before = object{}
	st.kept("comments", "comment")
	st.kept("praxis", "praxis")
	st.children()
}

func (st *step) movedFrom() object {
	form, id, _ := strings.Cut(text(st.after["parent"]), "#")
	parent := asObject(st.old[form][st.spec.FormKey])
	item := asObject(asObject(parent["children"])[text(st.after["id"])])
	if parent["id"] != id || item["form"] != nil {
		return nil
	}
	return item
}

func (st *step) sameAsItWas(item object, form string) bool {
	first, known := st.firsts[form]
	if known && first == nil {
		return true
	}
	if !known {
		first = st.world[form]
	}
	return first == nil || reflect.DeepEqual(item, asItem(asObject(first[st.spec.FormKey])))
}

func asItem(own object) object {
	item := maps.Clone(own)
	delete(item, "spec")
	delete(item, "parent")
	return item
}

func (st *step) move() {
	var changed []string
	for _, name := range []string{"state", "claim", "offered", "close", "verdict"} {
		if !reflect.DeepEqual(st.before[name], st.after[name]) {
			changed = append(changed, name)
		}
	}
	if len(changed) == 0 {
		return
	}
	from, to := standing(st.before, st.now), text(st.after["state"])
	result := text(asObject(st.after["close"])["result"])
	var fits []Action
	for _, a := range st.spec.Actions {
		if a.To == to && slices.Contains(a.From, from) &&
			(a.Types == nil || slices.Contains(a.Types, text(st.after["type"]))) &&
			(a.Results == nil || slices.Contains(a.Results, result)) &&
			!slices.ContainsFunc(changed, func(name string) bool { return !slices.Contains(a.Writes, name) }) {
			fits = append(fits, a)
		}
	}
	if len(fits) == 0 {
		st.add("no_such_step", st.ref, "from %s to %s %s by writing %s", from, to, result, strings.Join(changed, ", "))
		return
	}
	i := slices.IndexFunc(fits, func(a Action) bool { return st.isAny(a.By) })
	if i < 0 {
		for _, a := range fits {
			st.add("wrong_party", st.ref, "%s is done by %s", a.Name, strings.Join(a.By, ", "))
		}
		return
	}
	switch fits[i].Name {
	case "claim":
		st.term()
		st.mayStart()
		st.readsAnother()
	case "renew":
		st.term()
	case "close", "answer", "take out", "pass":
		closing := asObject(st.after["close"])
		st.named("close", closing["by"])
		if result == "done" {
			st.childrenRead()
			st.readsAnother()
		}
		var worked any
		if fits[i].Name == "pass" {
			worked = asObject(st.before["claim"])["by"]
		}
		if !reflect.DeepEqual(closing["work_by"], worked) {
			st.add("wrong_name", st.ref, "close names %v as who did the work, it was %v", closing["work_by"], worked)
		}
	case "send back", "take back":
		claim := asObject(st.after["claim"])
		if by := asObject(st.before["claim"])["by"]; !reflect.DeepEqual(claim["by"], by) {
			st.add("wrong_name", st.ref, "it goes back to %v, not to %v", by, claim["by"])
		}
		st.within(claim, st.spec.Limits.ClaimHours)
		if fits[i].Name == "send back" && !st.saysWhy() {
			st.add("without_why", st.ref, "say in a comment what is not right yet")
		}
	case "reopen":
		if !st.saysWhy() {
			st.add("without_why", st.ref, "add a comment in the same write")
		}
	}
}

func (st *step) term() {
	claim := asObject(st.after["claim"])
	st.named("claim", claim["by"])
	st.within(claim, st.spec.Limits.ClaimHours)
}

func (st *step) within(claim object, hours int) {
	until, ok := clock(claim["until"])
	longest := st.now.Add(time.Duration(hours) * time.Hour)
	if ok && (!until.After(st.now) || until.After(longest)) {
		st.add("claim_term", st.ref, "until %s, it is %s and this claim runs %d hours at most", claim["until"], st.now.Format(time.RFC3339), hours)
	}
}

func (st *step) mayStart() {
	if at, ok := clock(st.after["not_before"]); ok && at.After(st.now) {
		st.add("must_wait", st.ref, "not before %s", st.after["not_before"])
	}
	after, _ := st.after["after"].([]any)
	for _, ref := range after {
		if first := st.settled(text(ref)); first == nil {
			st.add("must_wait", st.ref, "%s does not read, so nobody knows whether it is closed", text(ref))
		} else if first.body["state"] != "closed" {
			st.add("must_wait", st.ref, "%s is still open", first.ref)
		}
	}
}

func (st *step) childrenRead() {
	form, _, _ := strings.Cut(st.ref, "#")
	for _, key := range sorted(asObject(st.after["children"])) {
		if at := form + "#" + key; !st.signs[at] && st.find(at) == nil {
			st.add("open_child", st.ref, "%s does not read, so nobody knows whether it is closed", st.moved[at])
		}
	}
}

func (st *step) readsAnother() {
	if st.after["type"] != "review" {
		return
	}
	read := st.find(st.nodes[st.ref].parent)
	if read == nil {
		return
	}
	by := worker(read.body)
	role := asObject(by["role"])["form"]
	if !same(by, st.actor) && slices.ContainsFunc(st.held, func(r Role) bool { return r.Form == role }) {
		st.add("own_review", st.ref, "you hold the role that works on %s", read.ref)
	}
}

func (c *checker) settled(ref string) *node {
	n := c.find(ref)
	for range len(c.nodes) {
		if n == nil {
			return nil
		}
		next := text(asObject(n.body["close"])["superseded_by"])
		if next == "" {
			return n
		}
		n = c.find(next)
	}
	return n
}

func (st *step) saysWhy() bool {
	old := asObject(st.before["comments"])
	for key, value := range asObject(st.after["comments"]) {
		if old[key] == nil && same(asObject(asObject(value)["by"]), st.actor) {
			return true
		}
	}
	return false
}

func (st *step) kept(field, what string) {
	old, now := asObject(st.before[field]), asObject(st.after[field])
	for _, key := range sorted(old) {
		if !reflect.DeepEqual(old[key], now[key]) {
			st.add("erased", st.ref, "%s %s was changed or removed", what, key)
		}
	}
	for _, key := range sorted(now) {
		if old[key] == nil {
			st.named(what+" "+key, asObject(now[key])["by"])
		}
	}
}

func (st *step) addition(old, now object) {
	var added, made []string
	form, _, _ := strings.Cut(st.ref, "#")
	for _, key := range sorted(now) {
		if child := st.find(form + "#" + key); old[key] == nil && (child == nil || child.body["carried"] == nil) && !st.movedIn(asObject(now[key])) {
			added = append(added, key)
		}
	}
	name := "child"
	before, after := asObject(st.before["praxis"]), asObject(st.after["praxis"])
	for _, key := range sorted(after) {
		if before[key] != nil {
			continue
		}
		name = "praxis"
		ids, _ := asObject(after[key])["made"].([]any)
		for _, id := range ids {
			made = append(made, text(id))
		}
	}
	if len(added)+len(made) == 0 || len(st.before) == 0 {
		return
	}
	st.permit(name)
	slices.Sort(made)
	if name == "praxis" && !slices.Equal(added, made) {
		st.add("no_evidence", st.ref, "the praxis names %v, the write adds %v", made, added)
	} else if name == "child" && len(added) > 1 {
		st.add("no_evidence", st.ref, "%d children at once: that is a praxis and names its evidence", len(added))
	}
}

func (st *step) movedIn(pointer object) bool {
	form := text(pointer["form"])
	keys, known := st.firsts[form]
	if !known {
		keys = st.old[form]
	}
	body := asObject(keys[st.spec.FormKey])
	return body != nil && body["parent"] != st.ref
}

func (st *step) hungHere(was, is object) bool {
	if len(st.before) == 0 || is["form"] == nil || is["moved"] == true {
		return false
	}
	return was == nil && st.movedIn(is) || was["moved"] == true
}

func (st *step) children() {
	old, now := asObject(st.before["children"]), asObject(st.after["children"])
	form, _, _ := strings.Cut(st.ref, "#")
	st.addition(old, now)
	if slices.ContainsFunc(sorted(now), func(key string) bool { return st.hungHere(asObject(old[key]), asObject(now[key])) }) {
		st.permit("child")
	}
	for _, key := range sorted(old) {
		if now[key] == nil {
			st.add("erased", st.ref, "item %s was removed: take it out instead", key)
		}
	}
	for _, key := range sorted(now) {
		was, is := asObject(old[key]), asObject(now[key])
		inner := &step{checker: st.checker, old: st.old, firsts: st.firsts, actor: st.actor, held: st.held, now: st.now, before: was, after: is, ref: form + "#" + key, parentHolder: holder(st.after, st.now)}
		switch {
		case was == nil:
			if is["form"] == nil {
				inner.run()
			}
		case reflect.DeepEqual(was, is):
		case was["form"] != nil && reflect.DeepEqual(was["form"], is["form"]):
		case was["form"] != nil:
			st.add("erased", st.ref, "the pointer to item %s was changed", key)
		case is["form"] != nil:
			st.permit("move out")
			if !st.sameAsItWas(was, text(is["form"])) {
				st.add("erased", st.ref, "item %s went on after it was copied to %s, and that would be lost", key, is["form"])
			}
		default:
			inner.run()
		}
	}
}

func (st *step) permit(name string) {
	a, state := st.spec.action(name), standing(st.before, st.now)
	if !slices.Contains(a.From, state) {
		st.add("no_such_step", st.ref, "%s is not done while %s", name, state)
	} else if !st.isAny(a.By) {
		st.add("wrong_party", st.ref, "%s is done by %s", name, strings.Join(a.By, ", "))
	}
}

func (st *step) named(what string, by any) {
	who := asObject(by)
	if !reflect.DeepEqual(who["figaro"], st.actor["figaro"]) || !reflect.DeepEqual(who["person"], st.actor["person"]) ||
		!reflect.DeepEqual(asObject(who["role"])["form"], asObject(st.actor["role"])["form"]) {
		st.add("wrong_name", st.ref, "%s names %v, %v acted", what, by, st.actor)
	}
}

func (st *step) isAny(parties []string) bool {
	return text(st.actor["person"]) != "" || slices.ContainsFunc(parties, st.is)
}

func (st *step) is(party string) bool {
	switch party {
	case "anyone":
		return true
	case "asker":
		by := asObject(asObject(st.before["asked"])["by"])
		role := asObject(by["role"])
		standsIn := role == nil && by["person"] == nil || st.gone(role)
		return answersFor(by, st.actor) || standsIn && st.is("owner")
	case "owner":
		single := asObject(st.old.beside(st.spec, st.node())["owner"])
		return sameRole(asObject(st.actor["role"]), asObject(st.before["owner"])) || single != nil && text(single["figaro"]) == text(st.actor["figaro"])
	case "holder":
		return answersFor(holder(st.before, st.now), st.actor)
	case "parent_holder":
		return answersFor(st.parentHolder, st.actor)
	case "reviewer":
		by := holder(st.before, st.now)
		role := asObject(by["role"])["form"]
		return by != nil && !same(by, st.actor) && !slices.ContainsFunc(st.held, func(r Role) bool { return r.Form == role })
	}
	return false
}

func answersFor(named, actor object) bool {
	if role := asObject(named["role"]); role != nil {
		return sameRole(role, asObject(actor["role"]))
	}
	for _, key := range []string{"person", "figaro"} {
		if want := text(named[key]); want != "" {
			return want == actor[key]
		}
	}
	return false
}

func (s *Spec) written(field string) bool {
	return slices.ContainsFunc(s.Actions, func(a Action) bool { return slices.Contains(a.Writes, field) })
}

func standing(body object, now time.Time) string {
	state := text(body["state"])
	if until, ok := clock(asObject(body["claim"])["until"]); state == "claimed" && ok && !until.After(now) {
		return "new"
	}
	return state
}

func holder(body object, now time.Time) object {
	if state := standing(body, now); state != "claimed" && state != "review" {
		return nil
	}
	return asObject(asObject(body["claim"])["by"])
}

func text(value any) string {
	s, _ := value.(string)
	return s
}
