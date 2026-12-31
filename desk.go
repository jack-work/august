package august

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"
)

var (
	ErrNoForm  = errors.New("no such form")
	ErrNoIssue = errors.New("no such issue")
	ErrMoved   = errors.New("the form was changed by another")
	ErrInput   = errors.New("not understood")
)

type Board struct {
	Keys    map[string]any
	Version uint64
}

type Listed struct {
	Form    string
	Name    string
	Written int64
}

type Caller struct {
	Figaro string
	Person string
	Roles  []Role
}

type Post struct {
	Role
	Holder string
}

type Forms interface {
	Read(ctx context.Context, form string) (Board, error)
	Write(ctx context.Context, form string, from Board, to map[string]any) error
	Mint(ctx context.Context, keys map[string]any) (string, error)
	Named(ctx context.Context, prefix string) ([]Listed, error)
	Full(ctx context.Context, form string) (string, error)
	Caller(ctx context.Context) (Caller, error)
	Posts(ctx context.Context) ([]Post, error)
	History(ctx context.Context, form string) ([]Writing, error)
	Figaro(ctx context.Context, id string) (name string, there bool, err error)
	Tell(ctx context.Context, id, said string) error
}

type Refused struct {
	Breaks []Break
	Before []Break
}

func (r *Refused) Error() string {
	said := "the spec does not allow this" + eachLine(r.Breaks)
	if len(r.Before) > 0 {
		said += "\nand the form breaks the spec already, mend that first" + eachLine(r.Before)
	}
	return said
}

type Desk struct {
	Spec  *Spec
	Forms Forms
	Now   func() time.Time
	NewID func() string
	As    string

	Behind []error
	dry    bool
}

const (
	tries     = 5
	mostForms = 2000
	namedAs   = "august "
)

func RandomID() string {
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

type draft struct {
	*Desk
	world  World
	actor  Actor
	posts  []Post
	now    time.Time
	ids    *[]string
	usedID int
	minted []string
	firsts World
	order  []string
	at     string
	behind Role
	ctx    context.Context
}

func (d *draft) id() string {
	if d.usedID == len(*d.ids) {
		*d.ids = append(*d.ids, d.NewID())
	}
	d.usedID++
	return (*d.ids)[d.usedID-1]
}

func (d *draft) mint(keys object) string {
	form := fmt.Sprintf("@%s%08x", strings.Repeat("f", 24), len(d.minted))
	d.minted = append(d.minted, form)
	d.world[form] = keys
	return form
}

func (d *draft) moment() string { return d.now.UTC().Format(time.RFC3339) }

func (d *Desk) change(ctx context.Context, refs []string, edit func(*draft) (string, error)) (string, error) {
	caller, posts, err := d.who(ctx)
	if err != nil {
		return "", err
	}
	acting, err := d.acting(caller)
	if err != nil {
		return "", err
	}
	behind, err := d.behind(ctx)
	if err != nil {
		return "", err
	}
	var ids []string
	born := map[string]string{}
	bodies := map[string]object{}
	var spare, touched []string
	now := d.Now().UTC().Truncate(time.Second)
	for range tries {
		boards, err := d.load(ctx, refs, false)
		if err != nil {
			return "", err
		}
		before := worldOf(boards)
		ref, after, dr, err := d.allowed(ctx, before, acting, posts, behind, now, &ids, edit)
		if err != nil {
			return "", d.standing(before, refs, err)
		}
		if err := secretIn(before, after); err != nil {
			return "", err
		}
		if d.dry {
			return ref, nil
		}
		for _, temp := range dr.minted {
			keys := renamed(after[temp], born).(object)
			if !reflect.DeepEqual(bodies[temp], keys) {
				form, err := d.forms().Mint(ctx, keys)
				if err != nil {
					return "", leftBehind(err, born, spare)
				}
				if old := born[temp]; old != "" {
					spare = append(spare, old)
				}
				born[temp], bodies[temp] = form, keys
				if err := d.landed(ctx, form, 0, keys); err != nil {
					return "", leftBehind(err, born, spare)
				}
			}
		}
		moved, written := false, map[string]bool{}
		for _, form := range append(slices.Clone(dr.order), sorted(before)...) {
			keys := renamed(after[form], born).(object)
			if written[form] || reflect.DeepEqual(before[form], keys) {
				continue
			}
			err := d.forms().Write(ctx, form, boards[form], keys)
			if errors.Is(err, ErrMoved) {
				moved = true
				break
			}
			if err != nil {
				return "", leftBehind(err, born, spare)
			}
			if err := d.landed(ctx, form, boards[form].Version, keys); err != nil {
				return "", leftBehind(err, born, spare)
			}
			written[form] = true
			touched = append(touched, form)
		}
		if !moved {
			for _, temp := range dr.minted {
				touched = append(touched, born[temp])
			}
			d.follow(ctx, before, append(touched, dr.order...))
			d.retireAll(ctx, spare)
			return renamed(ref, born).(string), nil
		}
	}
	return "", leftBehind(fmt.Errorf("%w, %d times in a row: try again", ErrMoved, tries), born, spare)
}

func (d *Desk) retireAll(ctx context.Context, spare []string) {
	for _, form := range spare {
		b, err := d.forms().Read(ctx, form)
		if err == nil && asObject(b.Keys[d.Spec.FormKey])["parent"] != nil {
			_, err = d.Repair(ctx, form)
		}
		if err != nil {
			d.Behind = append(d.Behind, fmt.Errorf("%s is a copy nothing needs, and it could not be retired: %w", form, err))
		}
	}
}

func (d *Desk) landed(ctx context.Context, form string, from uint64, want object) error {
	got, err := d.forms().Read(ctx, form)
	if err != nil {
		return fmt.Errorf("%s was written and does not read: %w", form, err)
	}
	if (from == 0 || got.Version == from+1) && !reflect.DeepEqual(got.Keys, want) {
		return fmt.Errorf("%s does not hold what was written: run august validate %s", form, form)
	}
	return nil
}

func (d *Desk) standing(before World, refs []string, err error) error {
	var refused *Refused
	if errors.As(err, &refused) {
		for _, ref := range refs {
			form, _, _ := strings.Cut(ref, "#")
			found := d.Spec.breaksOn(form, before[form])
			for _, at := range sorted(found) {
				refused.Before = append(refused.Before, found[at]...)
			}
		}
	}
	for _, ref := range refs {
		err = d.unread(before, ref, err)
	}
	return err
}

func leftBehind(err error, born map[string]string, spare []string) error {
	if len(born) == 0 {
		return err
	}
	forms := slices.Clone(spare)
	for _, temp := range sorted(born) {
		forms = append(forms, born[temp])
	}
	return fmt.Errorf("%w\nnew forms that nothing may point to: %s (august repair links an issue to its parent)", err, strings.Join(forms, " "))
}

func (d *Desk) allowed(ctx context.Context, before World, acting Caller, posts []Post, behind Role, now time.Time, ids *[]string, edit func(*draft) (string, error)) (string, World, *draft, error) {
	var refusal *Refused
	roles := rolesOf(posts)
	old := d.Spec.Check(before, roles).Breaks
	held := rolesHeld(acting, posts)
	for _, role := range d.seats(before, acting) {
		actor := Actor{Role: role, Figaro: acting.Figaro, Person: acting.Person, Held: held}
		dr := &draft{Desk: d, ctx: ctx, world: copied(before), actor: actor, posts: posts, behind: behind, now: now, ids: ids}
		ref, err := edit(dr)
		if err != nil && refusal != nil {
			return "", nil, nil, refusal
		} else if err != nil {
			return "", nil, nil, err
		}
		after := copied(dr.world)
		var fresh []Break
		for _, b := range d.Spec.CheckChange(before, after, roles, dr.firsts, actor, dr.now).Breaks {
			if !slices.Contains(old, b) {
				fresh = append(fresh, b)
			}
		}
		if len(fresh) == 0 {
			changed := 0
			for form := range before {
				if !reflect.DeepEqual(before[form], after[form]) {
					changed++
				}
			}
			if changed > 1 && dr.order == nil {
				return "", nil, nil, fmt.Errorf("one action may change one form, not %d", changed)
			}
			return ref, after, dr, nil
		}
		if refusal == nil {
			refusal = &Refused{Breaks: fresh}
		}
	}
	return "", nil, nil, refusal
}

func rolesHeld(acting Caller, posts []Post) []Role {
	var held []Role
	for _, p := range posts {
		if acting.Figaro != "" && p.Holder == acting.Figaro {
			held = append(held, p.Role)
		}
	}
	return held
}

func (d *Desk) who(ctx context.Context) (Caller, []Post, error) {
	caller, err := d.forms().Caller(ctx)
	if err != nil {
		return caller, nil, err
	}
	posts, err := d.forms().Posts(ctx)
	caller.Roles = nil
	for _, p := range posts {
		if caller.Figaro != "" && p.Holder == caller.Figaro {
			caller.Roles = append(caller.Roles, p.Role)
		}
	}
	return caller, posts, err
}

func (d *Desk) acting(caller Caller) (Caller, error) {
	if d.As == "" {
		return caller, nil
	}
	var held []Post
	for _, role := range caller.Roles {
		held = append(held, Post{Role: role})
	}
	role, err := roleNamed(held, d.As)
	if err != nil {
		return caller, fmt.Errorf("--as, among the roles you hold: %w", err)
	}
	caller.Roles = []Role{role}
	return caller, nil
}

func roleNamed(posts []Post, typed string) (Role, error) {
	var fits []Role
	var forms []string
	for _, p := range posts {
		if p.Name == typed || p.Form == typed {
			fits = append(fits, p.Role)
			forms = append(forms, p.Form)
		}
	}
	switch len(fits) {
	case 0:
		return Role{}, fmt.Errorf("%w: there is no role %q", ErrInput, typed)
	case 1:
		return fits[0], nil
	}
	return Role{}, fmt.Errorf("%w: %d roles are named %q, type the id of the one you mean: %s", ErrInput, len(fits), typed, strings.Join(forms, " "))
}

func rolesOf(posts []Post) Roles {
	roles := Roles{}
	for _, p := range posts {
		roles[p.Form] = p.Name
	}
	return roles
}

func (d *Desk) seats(w World, acting Caller) []Role {
	owners := map[string]bool{}
	for _, keys := range w {
		body := asObject(keys[d.Spec.FormKey])
		owners[text(asObject(body["owner"])["form"])] = true
	}
	roles := slices.SortedFunc(slices.Values(acting.Roles), func(a, b Role) int {
		return cmp.Or(cmp.Compare(btoi(owners[b.Form]), btoi(owners[a.Form])), strings.Compare(a.Form, b.Form))
	})
	if d.As != "" {
		return roles
	}
	return append(roles, Role{})
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (d *Desk) load(ctx context.Context, refs []string, texts bool) (map[string]Board, error) {
	boards := map[string]Board{}
	var queue []string
	for _, ref := range refs {
		form, _, err := ParseRef(ref)
		if err != nil {
			return nil, err
		}
		if full, err := d.Full(ctx, form); err != nil {
			return nil, err
		} else if full != form {
			return nil, fmt.Errorf("%w: %s is short for %s, name it whole", ErrInput, form, full)
		}
		if _, err := d.fetch(ctx, form, boards); err != nil {
			return nil, err
		}
		queue = append(queue, form)
	}
	for len(queue) > 0 {
		form := queue[0]
		queue = queue[1:]
		for _, next := range d.linked(boards[form].Keys, texts) {
			if _, ok := boards[next]; ok {
				continue
			}
			if len(boards) >= mostForms {
				return nil, fmt.Errorf("more than %d forms hang together with %s", mostForms, refs[0])
			}
			if _, err := d.fetch(ctx, next, boards); errors.Is(err, ErrNoForm) {
				continue
			} else if err != nil {
				return nil, err
			}
			queue = append(queue, next)
		}
	}
	return boards, nil
}

func (d *Desk) fetch(ctx context.Context, form string, boards map[string]Board) (Board, error) {
	b, err := d.forms().Read(ctx, form)
	if err != nil {
		return b, fmt.Errorf("%s: %w", form, err)
	}
	boards[form] = b
	return b, nil
}

func (d *Desk) linked(keys object, texts bool) []string {
	var out []string
	add := func(value any) {
		if form, _, _ := strings.Cut(text(value), "#"); formShape.MatchString(form) {
			out = append(out, form)
		}
	}
	var walk func(object)
	walk = func(body object) {
		add(body["parent"])
		add(body["form"])
		add(asObject(body["close"])["superseded_by"])
		after, _ := body["after"].([]any)
		for _, ref := range after {
			add(ref)
		}
		for _, key := range sorted(asObject(body["children"])) {
			walk(asObject(asObject(body["children"])[key]))
		}
		if !texts {
			return
		}
		add(asObject(body["text"])["blob"])
		add(asObject(asObject(body["offered"])["value"])["blob"])
		add(asObject(asObject(asObject(body["close"])["proof"])["value"])["blob"])
		for _, key := range sorted(asObject(body["comments"])) {
			add(asObject(asObject(asObject(body["comments"])[key])["text"])["blob"])
		}
	}
	walk(asObject(keys[d.Spec.FormKey]))
	return out
}

func ParseRef(ref string) (form, id string, err error) {
	form, id, named := strings.Cut(ref, "#")
	if !formShape.MatchString(form) || named && !idShape.MatchString(id) {
		shown := "what stands in its place"
		if len(ref) <= 60 && likeRef.MatchString(ref) {
			shown = ref
		}
		return "", "", fmt.Errorf("%w: %s is no issue: want @form#id, or @form for the issue the form holds", ErrInput, shown)
	}
	return form, id, nil
}

func (s *Spec) locate(w World, ref string) (body object, at string, err error) {
	form, id, err := ParseRef(ref)
	if err != nil {
		return nil, "", err
	}
	for range len(w) + 1 {
		root := asObject(w[form][s.FormKey])
		if root != nil && (id == "" || root["id"] == id) {
			return root, form + "#" + text(root["id"]), nil
		}
		child := asObject(asObject(root["children"])[id])
		if child == nil {
			break
		}
		next, pointer := child["form"].(string)
		if !pointer {
			return child, form + "#" + id, nil
		}
		form = next
	}
	return nil, "", fmt.Errorf("%s: %w", ref, ErrNoIssue)
}

func worldOf(boards map[string]Board) World {
	w := World{}
	for form, b := range boards {
		w[form] = b.Keys
	}
	return w
}

func copied(w World) World {
	raw, err := json.Marshal(w)
	if err != nil {
		panic(err)
	}
	var out World
	if err := json.Unmarshal(raw, &out); err != nil {
		panic(err)
	}
	return out
}

func renamed(value any, born map[string]string) any {
	switch v := value.(type) {
	case string:
		form, rest, _ := strings.Cut(v, "#")
		if to, ok := born[form]; ok {
			return to + v[len(form):len(v)-len(rest)] + rest
		}
	case object:
		out := object{}
		for key, inner := range v {
			out[key] = renamed(inner, born)
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, inner := range v {
			out[i] = renamed(inner, born)
		}
		return out
	}
	return value
}
