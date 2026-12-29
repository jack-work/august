package august

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

type Table struct {
	Roles      map[string]string `json:"roles"`
	States     map[string]string `json:"states"`
	Priorities map[string]string `json:"priorities"`
}

type Left struct {
	Field string `json:"field"`
	Bytes int    `json:"bytes"`
	Why   string `json:"why"`
}

type Carried struct {
	Key     string         `json:"key"`
	Ref     string         `json:"ref,omitempty"`
	Skipped string         `json:"skipped,omitempty"`
	Problem string         `json:"problem,omitempty"`
	Issue   map[string]any `json:"issue,omitempty"`
	Left    []Left         `json:"left,omitempty"`
}

func (c Carried) String() string {
	switch {
	case c.Skipped != "":
		return c.Key + "  skipped: " + c.Skipped
	case c.Problem != "":
		return c.Key + "  NOT CARRIED: " + c.Problem
	case c.Ref != "":
		return c.Key + "  is now " + c.Ref
	}
	return fmt.Sprintf("%s  would become %v %v %q of %v", c.Key, c.Issue["type"], c.Issue["state"], c.Issue["title"], asObject(c.Issue["owner"])["name"])
}

type carrying struct {
	*Desk
	table Table
	posts []Post
	form  string
	left  []Left
}

func (d *Desk) Convert(ctx context.Context, from string, table Table, write bool) ([]Carried, error) {
	form, _, err := ParseRef(from)
	if err != nil {
		return nil, err
	}
	for old, to := range table.States {
		if to != "new" && to != "claimed" && to != "closed" {
			return nil, fmt.Errorf("%w: the table makes the state %q into %q; it is new, claimed or closed", ErrInput, old, to)
		}
	}
	board, err := d.Forms.Read(ctx, form)
	if err != nil {
		return nil, err
	}
	_, posts, err := d.who(ctx)
	if err != nil {
		return nil, err
	}
	there, err := d.carriedAlready(ctx)
	if err != nil {
		return nil, err
	}
	var out []Carried
	queue := asObject(board.Keys["queue"])
	for _, key := range sorted(queue) {
		one := Carried{Key: key}
		source := form + " queue." + key
		c := &carrying{Desk: d, table: table, posts: posts, form: source}
		entry := asObject(queue[key])
		state, known := table.States[text(entry["state"])]
		switch {
		case entry == nil:
			one.Problem = "the entry is no object"
		case there[source] != "":
			one.Skipped = "carried already, " + there[source]
		case !known:
			one.Problem = fmt.Sprintf("the table does not know the state %q", text(entry["state"]))
		case state == "closed":
			one.Skipped = "closed there"
		default:
			c.carry(ctx, &one, entry, state, write)
		}
		out = append(out, one)
	}
	return out, nil
}

func (d *Desk) carriedAlready(ctx context.Context) (map[string]string, error) {
	forms, err := d.issues(ctx)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, form := range forms {
		b, err := d.Forms.Read(ctx, form)
		if err != nil {
			return nil, err
		}
		for id, body := range d.issuesOn(b.Keys) {
			if from := text(asObject(body["carried"])["from"]); from != "" {
				out[from] = form + "#" + id
			}
		}
	}
	return out, nil
}

func (c *carrying) carry(ctx context.Context, one *Carried, entry object, state string, write bool) {
	c.dry = !write
	defer func() { c.dry = false }()
	ref, err := c.change(ctx, nil, func(dr *draft) (string, error) {
		c.left = nil
		body, err := c.body(dr, entry, state)
		if err != nil {
			return "", err
		}
		one.Issue = body
		return dr.mint(object{"name": namedAs + text(body["id"]), dr.Spec.FormKey: body}) + "#" + text(body["id"]), nil
	})
	one.Left = c.left
	if err != nil {
		one.Problem, one.Issue = err.Error(), nil
		if errors.Is(err, ErrSecret) {
			one.Problem = ErrSecret.Error()
		}
		return
	}
	if write {
		one.Ref = ref
	}
}

func (c *carrying) leave(entry object, field, why string) {
	c.left = append(c.left, Left{field, encodedSize(entry[field]), why})
}

func (c *carrying) body(dr *draft, entry object, state string) (object, error) {
	owner, err := c.role(entry["owner"])
	if err != nil {
		return nil, fmt.Errorf("owner: %w", err)
	}
	title, said := c.words(entry)
	body := object{
		"spec": dr.Spec.Version, "id": dr.id(), "type": "work", "title": title, "text": dr.text(said),
		"owner": owner.object(), "asked": c.asked(dr, entry), "priority": c.priority(entry), "state": "new",
		"carried": object{"by": dr.actor.object(), "from": c.form},
	}
	if entry["kind"] == "review" {
		body["type"] = "review"
		change := asObject(entry["change"])
		body["subject"] = strings.TrimSpace(text(change["repo"]) + " " + text(change["head"]))
	}
	if state == "claimed" {
		if claim := c.claim(dr, entry); claim != nil {
			body["state"], body["claim"] = "claimed", claim
		}
	}
	placed := []string{"id", "kind", "title", "state", "state_at", "owner", "priority", "requested_by", "at"}
	for _, field := range sorted(entry) {
		switch {
		case slices.Contains(placed, field), field == "source" && entry[field] == "gluck", field == "claimed_by" && body["claim"] != nil,
			field == "body" && said != "" && text(asObject(entry[field])["text"]) != "" && len(asObject(entry[field])) == 1,
			field == "body" && text(entry[field]) != "" && said != "":
		case field == "claimed_by":
			c.leave(entry, field, "no claim that runs: the issue is new")
		case field == "parent", field == "children":
			c.leave(entry, field, "link it by hand when both are carried")
		default:
			c.leave(entry, field, "no place for it")
		}
	}
	return body, nil
}

func (c *carrying) words(entry object) (title, said string) {
	title = strings.Join(strings.Fields(text(entry["title"])), " ")
	said = text(entry["body"])
	if said == "" {
		said = text(asObject(entry["body"])["text"])
	}
	if limit := c.Spec.Limits.Title; len(title) > limit {
		whole := title
		cut := strings.ToValidUTF8(title[:limit-3], "")
		title = cut + "..."
		said = strings.TrimSpace(whole + "\n\n" + said)
	}
	if said == "" {
		said = title
	}
	return title, said
}

func (c *carrying) role(old any) (Role, error) {
	name := text(old)
	if name == "" {
		name = text(asObject(old)["role"])
	}
	to, known := c.table.Roles[name]
	if !known {
		return Role{}, fmt.Errorf("%w: the table does not know the role %q", ErrInput, name)
	}
	return roleNamed(c.posts, to)
}

func (c *carrying) actor(old any) object {
	who := asObject(old)
	out := object{}
	if role, err := c.role(old); err == nil {
		out["role"] = role.object()
	}
	if aria := text(who["aria"]); ariaShape.MatchString(aria) {
		out["figaro"] = aria
	}
	return out
}

func (c *carrying) asked(dr *draft, entry object) object {
	by := c.actor(entry["requested_by"])
	if len(by) == 0 {
		by = dr.actor.object()
		if entry["requested_by"] != nil {
			c.leave(entry, "requested_by", "neither a role of the table nor a figaro: who carried it stands as the asker")
		}
	}
	asked := object{"by": by, "at": dr.moment()}
	for _, field := range []string{"at", "state_at"} {
		if at, ok := anyTime(entry[field]); ok {
			asked["at"] = at.Format(time.RFC3339)
			break
		}
	}
	if entry["source"] == "gluck" {
		asked["for"] = "gluck"
	}
	return asked
}

func (c *carrying) priority(entry object) string {
	old := ""
	if entry["priority"] != nil {
		old = fmt.Sprint(entry["priority"])
	}
	to, known := c.table.Priorities[old]
	if !known {
		c.leave(entry, "priority", "the table does not know it: next")
		return "next"
	}
	return to
}

func (c *carrying) claim(dr *draft, entry object) object {
	by := c.actor(entry["claimed_by"])
	until, ok := anyTime(asObject(entry["claimed_by"])["lease_until"])
	if len(by) == 0 || !ok || !until.After(dr.now) {
		return nil
	}
	if longest := dr.now.Add(time.Duration(c.Spec.Limits.ClaimHours) * time.Hour); until.After(longest) {
		until = longest
	}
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
