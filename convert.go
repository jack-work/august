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
	"slices"
	"strings"
	"time"
)

type Table struct {
	Roles      map[string]string `json:"roles"`
	Lanes      []string          `json:"lanes"`
	People     map[string]string `json:"people"`
	States     map[string]string `json:"states"`
	Priorities map[string]string `json:"priorities"`
	Text       []string          `json:"text"`
	Comments   []string          `json:"comments"`
	Blockers   []string          `json:"blockers"`
	Drop       []string          `json:"drop"`
	Read       map[string]string `json:"read"`
	Entries    map[string]Said   `json:"entries"`
}

type Said struct {
	Title   string     `json:"title"`
	AskedBy string     `json:"asked_by"`
	Waits   *[]Waiting `json:"waits"`
}

type Waiting struct {
	Title    string   `json:"title"`
	Text     string   `json:"text"`
	Answerer string   `json:"answerer"`
	Options  []string `json:"options"`
}

const allOthers = "*"

type Left struct {
	Field string `json:"field"`
	Bytes int    `json:"bytes"`
	Why   string `json:"why"`
}

type Carried struct {
	Key     string `json:"key"`
	Digest  string `json:"digest"`
	Table   string `json:"table"`
	Ref     string `json:"ref,omitempty"`
	Skipped string `json:"skipped,omitempty"`
	Problem string `json:"problem,omitempty"`
	There   bool   `json:"carried_before,omitempty"`
	Would   *View  `json:"would,omitempty"`
	Left    []Left `json:"left,omitempty"`
}

func (c Carried) String() string {
	switch {
	case c.Skipped != "":
		return c.Key + "  skipped: " + c.Skipped
	case c.Problem != "":
		return c.Key + "  STOP: " + c.Problem
	case c.There:
		return c.Key + "  carried before, " + c.Ref
	case c.Ref != "":
		return c.Key + "  is now " + c.Ref
	}
	return c.Key + "  would become:"
}

const movedTo = "moved_to"

type carriedOver struct{ ref, sum string }

type conversion struct {
	desk  *Desk
	table Table
	posts []Post
	form  string
	queue object
	moves map[string]string
}

type carrying struct {
	*conversion
	*draft
	key      string
	entry    object
	said     string
	left     []Left
	comments object
}

func (d *Desk) Convert(ctx context.Context, from string, table Table, write bool, told func(Carried)) error {
	form, _, err := ParseRef(from)
	if err != nil {
		return err
	}
	for old, to := range table.States {
		if to != "new" && to != "claimed" && to != "closed" {
			return fmt.Errorf("%w: the table makes the state %q into %q; it is new, claimed or closed", ErrInput, old, to)
		}
	}
	board, err := d.forms().Read(ctx, form)
	if err != nil {
		return err
	}
	queue := asObject(board.Keys["queue"])
	if queue == nil {
		return fmt.Errorf("%w: %s has no entries under queue", ErrInput, form)
	}
	for _, key := range sorted(table.Entries) {
		if queue[key] == nil {
			return fmt.Errorf("%w: the table speaks of %s, and there is no such entry", ErrInput, key)
		}
	}
	_, posts, err := d.who(ctx)
	if err != nil {
		return err
	}
	there, err := d.carriedAlready(ctx)
	if err != nil {
		return err
	}
	unread := table
	unread.Read = nil
	names := digest(unread)
	c := &conversion{desk: d, table: table, posts: posts, form: form, queue: queue, moves: map[string]string{}}
	for key, value := range queue {
		if to := table.States[text(asObject(value)["state"])]; to == "new" || to == "claimed" {
			c.moves[key] = there[c.source(key)].ref
		}
	}
	for _, key := range parentsFirst(queue) {
		one := Carried{Key: key, Digest: digest(queue[key]), Table: names}
		before := there[c.source(key)]
		entry := asObject(queue[key])
		state, known := table.States[text(entry["state"])]
		parent := text(entry["parent"])
		switch {
		case before.ref != "":
			c.carry(ctx, &one, entry, false)
			one.Ref, one.Would, one.There, one.Problem = before.ref, nil, true, ""
			if one.Digest != before.sum && text(entry[movedTo]) != before.ref {
				one.Problem = "it is " + before.ref + " and has CHANGED there since: say in a comment on the issue what is new"
			}
		case entry == nil:
			one.Problem = "the entry is no object"
		case !known:
			one.Problem = fmt.Sprintf("the table does not know the state %q", text(entry["state"]))
		case state == "closed":
			one.Skipped = "closed there"
		case write && table.Read[key] != one.Digest:
			one.Problem = "nobody has read it as it stands now: do the dry run again and put its digest under read in the table"
		case write && c.carries(parent) && c.moves[parent] == "":
			one.Problem = "its parent " + parent + " is not carried"
		default:
			if write {
				if there, err = d.carriedAlready(ctx); err != nil {
					return err
				}
				if there[c.source(key)].ref != "" {
					return fmt.Errorf("%s was carried by another since this run began: start again when he is done", key)
				}
			}
			c.carry(ctx, &one, entry, write)
			c.moves[key] = one.Ref
		}
		told(one)
	}
	return nil
}

func (c *conversion) source(key string) string { return c.form + " queue." + key }

func (c *conversion) carries(key string) bool {
	_, moves := c.moves[key]
	return moves
}

func parentsFirst(queue object) []string {
	var out []string
	seen := map[string]bool{}
	var visit func(string)
	visit = func(key string) {
		if seen[key] {
			return
		}
		seen[key] = true
		if parent := text(asObject(queue[key])["parent"]); queue[parent] != nil {
			visit(parent)
		}
		out = append(out, key)
	}
	for _, key := range sorted(queue) {
		visit(key)
	}
	return out
}

func digest(value any) string {
	raw, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func (d *Desk) carriedAlready(ctx context.Context) (map[string]carriedOver, error) {
	forms, err := d.issues(ctx)
	if err != nil {
		return nil, err
	}
	out, copies := map[string]carriedOver{}, map[string]carriedOver{}
	for _, form := range forms {
		b, err := d.forms().Read(ctx, form)
		if err != nil {
			return nil, err
		}
		found := out
		if copied, _, err := d.isCopy(ctx, form, b.Keys, nil); err != nil {
			return nil, err
		} else if copied {
			found = copies
		}
		for id, body := range d.issuesOn(b.Keys) {
			carried := asObject(body["carried"])
			if from := text(carried["from"]); from != "" {
				found[from] = carriedOver{form + "#" + id, text(carried["sha256"])}
			}
		}
	}
	maps.Copy(copies, out)
	return copies, nil
}

func (c *conversion) carry(ctx context.Context, one *Carried, entry object, write bool) {
	c.desk.dry = !write
	defer func() { c.desk.dry = false }()
	parent := c.moves[text(entry["parent"])]
	var refs []string
	if parent != "" {
		refs = append(refs, parent)
	}
	ref, err := c.desk.change(ctx, refs, func(dr *draft) (string, error) {
		entry := &carrying{conversion: c, draft: dr, key: one.Key, entry: entry, comments: object{}}
		body, err := entry.body()
		one.Left = entry.left
		if err != nil {
			return "", err
		}
		var ref string
		if parent == "" {
			ref = dr.mint(object{"name": namedAs + text(body["id"]), dr.Spec.FormKey: body}) + "#" + text(body["id"])
		} else {
			above, at, err := dr.parent(parent)
			if err != nil {
				return "", err
			}
			if ref, err = dr.place(above, at, body, Order{Own: true, Beside: true}); err != nil {
				return "", err
			}
		}
		if !write {
			one.Would = dr.shown(ref)
		}
		return ref, nil
	})
	if err != nil {
		one.Problem, one.Would = err.Error(), nil
		if errors.Is(err, ErrSecret) {
			one.Problem = ErrSecret.Error() + ", in " + strings.Join(secretFields(entry), ", ")
		}
		return
	}
	if write {
		one.Ref = ref
	}
}

func secretFields(entry object) []string {
	var out []string
	for _, field := range sorted(entry) {
		found := false
		eachText(object{field: entry[field]}, func(s string) { found = found || looksSecret(s) })
		if found {
			out = append(out, field)
		}
	}
	return out
}

func (d *draft) shown(ref string) *View {
	w := copied(d.world)
	c := d.Spec.examine(w, nil)
	v := c.view(c.nodes[ref], d.now)
	for _, child := range c.childrenOf(c.nodes[ref]) {
		v.Children = append(v.Children, c.view(child, d.now))
	}
	v.Texts = d.Spec.texts(w)
	return &v
}

func (c *carrying) leave(field, why string) {
	c.left = append(c.left, Left{field, encodedSize(c.entry[field]), why})
}

func (c *carrying) body() (object, error) {
	owner, err := c.role(c.entry["owner"])
	if err != nil {
		return nil, fmt.Errorf("owner: %w", err)
	}
	if asObject(c.entry["owner"]) != nil {
		c.rest("owner", "role")
	}
	id := c.id()
	title, said := c.words()
	asked, err := c.asked()
	if err != nil {
		return nil, err
	}
	body := object{
		"spec": c.Spec.Version, "id": id, "type": "work", "title": title, "text": c.text(said),
		"owner": owner.object(), "asked": asked, "priority": c.priority(), "state": "new",
		"carried": object{"by": c.draft.actor.object(), "from": c.source(c.key), "sha256": digest(c.entry)},
	}
	if c.entry["kind"] == "review" {
		body["type"] = "review"
		body["subject"] = c.line(subject(c.entry["change"]))
	}
	state := text(c.entry["state"])
	if state != "posted" && state != "new" {
		if claim := c.claim(); claim != nil {
			body["state"], body["claim"] = "claimed", claim
		} else if state == "claimed" && isEmpty(c.entry["claimed_by"]) {
			c.leave("state", "claimed there, and nothing says by whom: the issue is new")
		}
	}
	children := object{}
	if waits := c.table.Entries[c.key].Waits; waits != nil {
		for i, w := range *waits {
			child := c.waiting(w, i, body)
			children[text(child["id"])] = child
		}
	}
	for _, field := range sorted(c.entry) {
		c.place(field, body, children)
	}
	if len(children) > 0 {
		body["children"] = children
	}
	switch {
	case state == "posted" || state == "new" || state == "claimed" && (body["state"] == "claimed" || isEmpty(c.entry["claimed_by"])):
	case len(children) > 0:
		c.leave("state", fmt.Sprintf("%s there; here %s, and held by the children that block it", state, body["state"]))
	case c.table.Entries[c.key].Waits != nil:
		c.leave("state", fmt.Sprintf("%s there; here %s, and the table says that nothing holds it", state, body["state"]))
	default:
		c.leave("state", fmt.Sprintf("%s there; here %s, and no field of the table says what it waits for", state, body["state"]))
	}
	if len(c.comments) > 0 {
		body["comments"] = c.comments
	}
	return body, nil
}

func subject(change any) string {
	changes, several := change.([]any)
	if !several {
		changes = []any{change}
	}
	var out []string
	for _, one := range changes {
		out = append(out, strings.TrimSpace(text(asObject(one)["repo"])+" "+text(asObject(one)["head"])))
	}
	return strings.Join(out, ", ")
}

func (c *carrying) place(field string, body, children object) {
	value := c.entry[field]
	switch field {
	case "title", "state", "owner", "priority", "requested_by", "at", "state_at":
		return
	case "id":
		if value != c.key {
			c.leave(field, "it stands under another key, "+c.key)
		}
		return
	case "kind":
		if value != "work" && value != "review" {
			c.leave(field, "carried as work")
		}
		return
	case "claimed_by":
		if value != nil && body["claim"] == nil {
			c.leave(field, "no claim that runs: the issue is new")
		}
		return
	case "parent":
		if parent := text(value); parent != "" && !c.carries(parent) {
			c.leave(field, parent+" is not carried")
		}
		return
	case "children":
		c.offspring(value)
		return
	}
	switch {
	case isEmpty(value), c.isFor(field), field == c.said:
	case slices.Contains(c.table.Blockers, field) && c.table.Entries[c.key].Waits != nil:
		c.comment(field, value)
	case slices.Contains(c.table.Blockers, field):
		child := c.blocker(field, body)
		children[text(child["id"])] = child
	case slices.Contains(c.table.Comments, field):
		c.comment(field, value)
	case slices.Contains(c.table.Text, field):
	case slices.Contains(c.table.Drop, field):
		c.leave(field, "the table drops it")
	case field == "body" && text(asObject(value)["text"]) != "":
		c.rest(field, "text")
	case field == "body" && text(value) != "":
	case slices.Contains(c.table.Comments, allOthers):
		c.comment(field, value)
	default:
		c.leave(field, "no place for it")
	}
}

func isEmpty(value any) bool {
	switch v := value.(type) {
	case nil:
		return true
	case string:
		return strings.TrimSpace(v) == ""
	case []any:
		return len(v) == 0
	case object:
		return len(v) == 0
	}
	return false
}

func (c *carrying) rest(field string, placed ...string) {
	rest := maps.Clone(asObject(c.entry[field]))
	for _, key := range placed {
		delete(rest, key)
	}
	maps.DeleteFunc(rest, func(_ string, value any) bool { return isEmpty(value) })
	if len(rest) == 0 {
		return
	}
	if slices.Contains(c.table.Comments, field) || slices.Contains(c.table.Comments, allOthers) {
		c.comment(field, rest)
		return
	}
	for _, key := range sorted(rest) {
		c.left = append(c.left, Left{field + "." + key, encodedSize(rest[key]), "no place for it"})
	}
}

func (c *carrying) offspring(value any) {
	if isEmpty(value) {
		return
	}
	children, isList := value.([]any)
	if !isList || slices.ContainsFunc(children, func(child any) bool {
		return !c.carries(text(child)) || asObject(c.queue[text(child)])["parent"] != c.key
	}) {
		c.leave("children", "not all of them are carried and name it as their parent")
	}
}

func (c *carrying) comment(field string, value any) {
	if items, ok := value.([]any); ok && !slices.ContainsFunc(items, func(item any) bool { return remark(item) == "" }) {
		for _, item := range items {
			c.remarked(field, asObject(item))
		}
		return
	}
	if remark(value) != "" {
		c.remarked(field, asObject(value))
		return
	}
	c.speak(field+":\n\n"+spoken(value), c.moment())
}

func remark(value any) string {
	for _, key := range []string{"note", "text"} {
		if text(asObject(value)[key]) != "" {
			return key
		}
	}
	return ""
}

func (c *carrying) remarked(field string, value object) {
	key := remark(value)
	rest := maps.Clone(value)
	delete(rest, key)
	head := field
	if len(rest) > 0 {
		head += "\n" + spoken(rest)
	}
	at := c.moment()
	if said, ok := anyTime(value["at"]); ok {
		at = said.Format(time.RFC3339)
	}
	c.speak(head+"\n\n"+text(value[key]), at)
}

func (c *carrying) speak(said, at string) {
	c.comments[c.id()] = object{"by": c.draft.actor.object(), "at": at, "text": c.text("From the old entry, " + said)}
}

func (c *carrying) held(from string, body object) object {
	return object{
		"id": c.id(), "type": "work", "owner": body["owner"], "asked": body["asked"], "priority": body["priority"],
		"state": "new", "blocks": true,
		"carried": object{"by": c.draft.actor.object(), "from": c.source(c.key) + " " + from, "sha256": digest(c.entry)},
	}
}

func (c *carrying) waiting(w Waiting, i int, body object) object {
	child := c.held(fmt.Sprintf("waits %d", i+1), body)
	child["title"], child["text"] = w.Title, c.text(cmp.Or(w.Text, w.Title))
	if w.Answerer != "" {
		child["type"], child["answerer"] = "question", w.Answerer
	}
	if len(w.Options) > 0 {
		child["options"] = listed(w.Options)
	}
	return child
}

func (c *carrying) blocker(field string, body object) object {
	said := spoken(c.entry[field])
	child := c.held(field, body)
	title := "Wait for: " + said
	if name, asks, ok := strings.Cut(said, ":"); ok && c.table.People[name] != "" {
		child["type"], child["answerer"] = "question", c.table.People[name]
		title = strings.TrimSpace(asks)
	}
	child["title"] = c.line(title)
	child["text"] = c.text(said)
	return child
}

func (c *carrying) line(said string) string {
	said = strings.Join(strings.Fields(said), " ")
	if limit := c.Spec.Limits.Title; len(said) > limit {
		return strings.ToValidUTF8(said[:limit-3], "") + "..."
	}
	return said
}

func (c *carrying) words() (title, said string) {
	whole := strings.Join(strings.Fields(text(c.entry["title"])), " ")
	title = c.line(cmp.Or(c.table.Entries[c.key].Title, whole))
	if title != whole {
		said = whole
	}
	asks := false
	for _, field := range append([]string{"body"}, c.table.Text...) {
		more := c.entry[field]
		if body := asObject(more); field == "body" && body != nil {
			more = body["text"]
		}
		if isEmpty(more) || asks && slices.Contains(c.table.Comments, field) {
			continue
		}
		if slices.Contains(c.table.Comments, field) {
			c.said = field
		}
		piece := spoken(more)
		if asks {
			piece = field + ":\n" + piece
		}
		said = strings.TrimSpace(said + "\n\n" + piece)
		asks = true
	}
	if said == "" {
		said = title
	}
	return title, said
}

func spoken(value any) string {
	var lines []string
	add := func(head string, inner any) {
		lines = append(lines, head+strings.ReplaceAll(spoken(inner), "\n", "\n  "))
	}
	switch v := value.(type) {
	case string:
		return strings.TrimSpace(v)
	case []any:
		for _, item := range v {
			add("- ", item)
		}
	case object:
		for _, key := range sorted(v) {
			add(key+": ", v[key])
		}
	default:
		return fmt.Sprint(v)
	}
	return strings.Join(lines, "\n")
}

func (c *carrying) role(old any) (Role, error) {
	name := text(old)
	if name == "" {
		name = text(asObject(old)["role"])
	}
	to, known := c.table.Roles[name]
	if !known && formShape.MatchString(name) {
		to, known = name, true
	}
	if !known {
		return Role{}, fmt.Errorf("%w: the table does not know the role %q", ErrInput, name)
	}
	return roleNamed(c.conversion.posts, to)
}

func (c *carrying) actor(field string) (object, []string) {
	old, out := c.entry[field], object{}
	var placed []string
	if aria := text(asObject(old)["aria"]); ariaShape.MatchString(aria) {
		out["figaro"], placed = aria, append(placed, "aria")
	}
	if slices.Contains(c.table.Lanes, text(out["figaro"])) {
		return out, append(placed, "role")
	}
	if role, err := c.role(old); err == nil {
		out["role"], placed = role.object(), append(placed, "role")
	}
	return out, placed
}

func (c *carrying) asked() (object, error) {
	by, placed := c.actor("requested_by")
	if name := c.table.Entries[c.key].AskedBy; name != "" {
		role, err := c.role(name)
		if err != nil {
			return nil, fmt.Errorf("asked_by: %w", err)
		}
		by, placed = object{"role": role.object()}, nil
	}
	if len(by) == 0 {
		by = c.draft.actor.object()
		c.leave("requested_by", "it names nobody known who asked: who carried it stands as the asker")
	}
	name, comments := c.entry["requested_by"], slices.Contains(c.table.Comments, "requested_by") || slices.Contains(c.table.Comments, allOthers)
	if asObject(name) != nil {
		c.rest("requested_by", placed...)
	} else if text(name) != "" && len(placed) == 0 && comments {
		c.comment("requested_by", name)
	} else if text(name) != "" && len(placed) == 0 && c.table.Entries[c.key].AskedBy != "" {
		c.leave("requested_by", "the table names another who asked")
	}
	asked := object{"by": by, "at": c.moment()}
	at, known := anyTime(c.entry["at"])
	changed, moved := anyTime(c.entry["state_at"])
	switch {
	case known:
		asked["at"] = at.Format(time.RFC3339)
		if moved {
			c.leave("state_at", "an issue has no time of its last change; its history begins now")
		}
	case moved:
		asked["at"] = changed.Format(time.RFC3339)
		c.leave("state_at", "nothing says when it was asked: the time of its last change stands for that")
	}
	for _, field := range []string{"at", "state_at"} {
		if _, ok := anyTime(c.entry[field]); !ok && !isEmpty(c.entry[field]) {
			c.leave(field, "no time that reads")
		}
	}
	for _, field := range []string{"source", "principal"} {
		if c.isFor(field) {
			asked["for"] = c.table.People[text(c.entry[field])]
			break
		}
	}
	return asked, nil
}

func (c *carrying) isFor(field string) bool {
	return (field == "source" || field == "principal") && c.table.People[text(c.entry[field])] != ""
}

func (c *carrying) priority() string {
	old := ""
	if c.entry["priority"] != nil {
		old = fmt.Sprint(c.entry["priority"])
	}
	to, known := c.table.Priorities[old]
	if !known {
		c.leave("priority", "the table does not know it: next")
		return "next"
	}
	return to
}

func (c *carrying) claim() object {
	by, placed := c.actor("claimed_by")
	until, ok := anyTime(asObject(c.entry["claimed_by"])["lease_until"])
	if len(by) == 0 || !ok || !until.After(c.now) {
		return nil
	}
	if longest := c.now.Add(time.Duration(c.Spec.Limits.CarriedHours) * time.Hour); until.After(longest) {
		until = longest
		c.leave("claimed_by", "it ran longer than a carried claim may: cut to "+until.Format(time.RFC3339))
	}
	if role := asObject(by["role"]); role != nil && by["figaro"] != nil && !slices.ContainsFunc(c.conversion.posts, func(p Post) bool {
		return p.Form == role["form"] && p.Holder == by["figaro"]
	}) {
		c.leave("claimed_by", "its figaro does not hold the role now: the claim is the role's, unless the table names the figaro under lanes")
	}
	c.rest("claimed_by", append(placed, "lease_until")...)
	return object{"by": by, "until": until.Format(time.RFC3339)}
}

func anyTime(value any) (time.Time, bool) {
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04Z07:00"} {
		if at, err := time.Parse(layout, text(value)); err == nil {
			return at.UTC().Truncate(time.Second), true
		}
	}
	return time.Time{}, false
}
