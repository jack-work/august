package august

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

type World map[string]map[string]any

type Break struct {
	Rule  string `json:"rule"`
	At    string `json:"at"`
	Field string `json:"field,omitempty"`
	Say   string `json:"say"`
}

type Role struct {
	Form string `json:"form"`
	Name string `json:"name"`
}

type Roles map[string]string

type Report struct {
	Breaks []Break  `json:"breaks"`
	Notes  []Break  `json:"notes"`
	Unread []string `json:"unread"`
}

var (
	idShape    = regexp.MustCompile(`^[0-9a-f]{12}$`)
	formShape  = regexp.MustCompile(`^@(?:[0-9a-f]{8}|[0-9a-f]{32})$`)
	ariaShape  = regexp.MustCompile(`^[0-9a-f]{32}$`)
	placeShape = regexp.MustCompile(`^(?:@(?:[0-9a-f]{8}|[0-9a-f]{32})(?:#[0-9a-f]{12})?|[0-9a-f]{32})$`)
	refShape   = regexp.MustCompile(`^@(?:[0-9a-f]{8}|[0-9a-f]{32})#[0-9a-f]{12}$`)
	likeRef    = regexp.MustCompile(`^[@#0-9a-f]+$`)
	shaShape   = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

type object = map[string]any

type node struct {
	ref    string
	body   object
	inline bool
	parent string
}

type checker struct {
	spec    *Spec
	world   World
	roles   Roles
	nodes   map[string]*node
	moved   map[string]string
	signs   map[string]bool
	report  Report
	missing map[string]bool
}

func (s *Spec) Check(w World, roles Roles) Report {
	return s.examine(w, roles).report
}

func (s *Spec) examine(w World, roles Roles) *checker {
	c := &checker{spec: s, world: w, roles: roles, nodes: map[string]*node{}, moved: map[string]string{}, signs: map[string]bool{}, missing: map[string]bool{}}
	for _, form := range sorted(w) {
		c.form(form)
	}
	seen, carried := map[string]string{}, map[string]string{}
	for _, ref := range sorted(c.nodes) {
		id := c.nodes[ref].ref[strings.IndexByte(ref, '#')+1:]
		if copied, _ := c.isCopy(c.nodes[ref]); copied && retired(c.nodes[ref].body, id) {
			continue
		}
		if first, ok := seen[id]; ok {
			c.add("duplicate_id", ref, "also the id of %s", first)
		}
		seen[id] = ref
		if from := text(asObject(c.nodes[ref].body["carried"])["from"]); from != "" {
			if first, ok := carried[from]; ok {
				c.add("carried_twice", ref, "%s is also %s", from, first)
			}
			carried[from] = ref
		}
		c.links(c.nodes[ref])
		c.owner(c.nodes[ref])
	}
	c.rings()
	c.report.Unread = sorted(c.missing)
	return c
}

func (c *checker) add(rule, at, say string, args ...any) {
	c.report.Breaks = append(c.report.Breaks, Break{Rule: rule, At: at, Say: fmt.Sprintf(say, args...)})
}

func (c *checker) addField(rule, at, field, say string, args ...any) {
	c.report.Breaks = append(c.report.Breaks, Break{rule, at, field, field + ": " + fmt.Sprintf(say, args...)})
}

func (c *checker) form(form string) {
	body, ok := c.world[form][c.spec.FormKey].(object)
	held := 0
	for _, key := range []string{c.spec.FormKey, c.spec.BlobKey, c.spec.IndexKey, c.spec.WaitsKey} {
		if c.world[form][key] != nil {
			held++
		}
	}
	if held > 1 {
		c.add("two_in_one", form, "it holds more than one of %s, %s, %s and %s", c.spec.FormKey, c.spec.BlobKey, c.spec.IndexKey, c.spec.WaitsKey)
	}
	if blob, isBlob := c.world[form][c.spec.BlobKey].(object); isBlob && !ok {
		c.shape(form, "", "blob", blob, nil)
		return
	}
	if index, isIndex := c.world[form][c.spec.IndexKey].(object); isIndex && !ok {
		c.shape(form, "", "index", index, nil)
		return
	}
	if waits, isWaits := c.world[form][c.spec.WaitsKey].(object); isWaits && !ok {
		c.shape(form, "", "waits", waits, nil)
		return
	}
	if !ok {
		c.add("not_an_issue", form, "neither %s nor %s holds an object", c.spec.FormKey, c.spec.BlobKey)
		return
	}
	id, parent := text(body["id"]), text(body["parent"])
	n := &node{ref: form + "#" + id, body: body, parent: parent}
	if name, named := c.world[form]["name"]; named && name != namedAs+id {
		c.addField("wrong_key", n.ref, "id", "the form is named %v and would have to be %q", name, namedAs+id)
	}
	c.issue(n)
	if size := encodedSize(body); size > c.spec.Limits.Issue {
		c.add("too_long", n.ref, "the issue takes %d bytes, the limit is %d: go on in a child, or put its text in a blob", size, c.spec.Limits.Issue)
	}
	total := 0
	for _, key := range sorted(asObject(body["children"])) {
		at := form + "#" + key
		child := asObject(asObject(body["children"])[key])
		if child == nil {
			continue
		}
		if to, ok := child["form"].(string); ok {
			c.moved[at] = to + "#" + key
			c.signs[at] = child["moved"] == true
			continue
		}
		c.issue(&node{ref: at, body: child, inline: true, parent: n.ref})
		if child["id"] != key {
			c.addField("wrong_key", at, "id", "the item's own id is %v", child["id"])
		}
		size := encodedSize(child)
		total += size
		if size > c.spec.Limits.Inline {
			c.add("too_long", at, "the inline item takes %d bytes, the limit is %d: move it out", size, c.spec.Limits.Inline)
		}
	}
	if total > c.spec.Limits.InlineTotal {
		c.add("too_long", n.ref, "the inline items take %d bytes, the limit is %d: move one out", total, c.spec.Limits.InlineTotal)
	}
}

func (c *checker) issue(n *node) {
	c.nodes[n.ref] = n
	c.shape(n.ref, "", "issue", n.body, circumstances(n.body, n.inline))
	if beside := c.world.beside(c.spec, n); beside != nil {
		c.shape(n.ref, "beside.", "beside", beside, nil)
	}
	closing := asObject(n.body["close"])
	proof := asObject(closing["proof"])
	result, kind := text(closing["result"]), text(proof["kind"])
	if accepted := c.spec.proofsOf(text(n.body["type"]), result); accepted != nil && slices.Contains(c.spec.names("proofs"), kind) && !slices.Contains(accepted, kind) {
		c.addField("bad_proof", n.ref, "close.proof.kind", "%s takes %s, not %s", result, strings.Join(accepted, ", "), kind)
	}
	if offered := asObject(n.body["offered"]); offered != nil {
		if accepted := c.spec.proofsOf(text(n.body["type"]), "done"); !slices.Contains(accepted, text(offered["kind"])) {
			c.addField("bad_proof", n.ref, "offered.kind", "a reader takes %s, not %v", strings.Join(accepted, ", "), offered["kind"])
		}
	}
	if options, _ := n.body["options"].([]any); proof["option"] != nil && !slices.ContainsFunc(options, func(one any) bool { return reflect.DeepEqual(one, proof["option"]) }) {
		c.addField("bad_proof", n.ref, "close.proof.option", "it is none of those the question offers")
	}
	c.praxis(n)
}

func (c *checker) owner(n *node) {
	owner := asObject(n.body["owner"])
	name, there := c.roles[text(owner["form"])]
	switch {
	case c.roles == nil || owner == nil || n.body["state"] == "closed":
	case !there:
		c.add("no_owner", n.ref, "%v %v", owner["name"], owner["form"])
	case name != owner["name"]:
		c.report.Notes = append(c.report.Notes, Break{Rule: "renamed", At: n.ref, Say: fmt.Sprintf("%v is %s now", owner["name"], name)})
	}
}

func (c *checker) gone(role object) bool {
	_, there := c.roles[text(role["form"])]
	return c.roles != nil && role != nil && !there
}

func (c *checker) praxis(n *node) {
	for _, key := range sorted(asObject(n.body["praxis"])) {
		made, _ := asObject(asObject(n.body["praxis"])[key])["made"].([]any)
		for _, id := range made {
			if asObject(n.body["children"])[text(id)] == nil {
				c.addField("dangling", n.ref, "praxis."+key+".made", "there is no child %v", id)
			}
		}
	}
}

func circumstances(body object, inline bool) map[string]string {
	place := "root"
	if inline {
		place = "inline"
	} else if body["parent"] != nil {
		place = "child"
	}
	return map[string]string{
		"place":  place,
		"type":   text(body["type"]),
		"state":  text(body["state"]),
		"result": text(asObject(body["close"])["result"]),
	}
}

func (s *Spec) belongs(f Field, now map[string]string) (yes, known bool) {
	lists := map[string][]string{"type": s.names("types"), "state": s.names("states"), "result": s.names("results"), "proof": s.names("proofs"), "place": {"root", "child", "inline"}}
	yes, known = true, true
	for key, allowed := range f.Only {
		if slices.Contains(allowed, now[key]) {
			continue
		}
		yes = false
		if now[key] != "" && !slices.Contains(lists[key], now[key]) {
			known = false
		}
	}
	return yes, known
}

func (c *checker) shape(at, path, name string, body object, now map[string]string) {
	fields := c.spec.Shapes[name]
	if name == "proof" {
		proof := map[string]string{"proof": text(body["kind"])}
		for key, value := range now {
			proof[key] = value
		}
		now = proof
	}
	for _, key := range sorted(body) {
		if !slices.ContainsFunc(fields, func(f Field) bool { return f.Name == key }) {
			c.addField("unknown_field", at, path+key, "%s has no such field", article(name))
		}
	}
	for _, f := range fields {
		value, present := body[f.Name]
		yes, known := c.spec.belongs(f, now)
		switch {
		case !present && f.Required && yes:
			c.addField("missing_field", at, path+f.Name, "it is missing: %s", f.Say)
		case present && !yes && known:
			c.addField("misplaced_field", at, path+f.Name, "only with %s", conditions(f.Only))
		}
		if present {
			c.value(at, path, f, value, now)
		}
	}
	if name == "actor" && len(body) == 0 {
		c.addField("missing_field", at, strings.TrimSuffix(path, "."), "an actor names a role, a figaro or a person")
	}
}

func (c *checker) value(at, path string, f Field, value any, now map[string]string) {
	field := path + f.Name
	wrong := func(want string) { c.addField("wrong_kind", at, field, "wants %s", want) }
	text, isText := value.(string)
	switch f.Kind {
	case "spec":
		if value != float64(c.spec.Version) {
			wrong(fmt.Sprintf("the number %d", c.spec.Version))
		}
	case "count":
		if n, ok := value.(float64); !ok || n < 0 || n != float64(int64(n)) {
			wrong("a whole number")
		}
	case "bool":
		if _, ok := value.(bool); !ok {
			wrong("true or false")
		}
	case "id":
		if !idShape.MatchString(text) {
			wrong("12 hex digits")
		}
	case "form":
		if !formShape.MatchString(text) {
			wrong("@ and 32 hex digits, or the 8 of an old form")
		}
	case "aria":
		if !ariaShape.MatchString(text) {
			wrong("32 hex digits")
		}
	case "place":
		if !placeShape.MatchString(text) {
			wrong("@form, @form#id or the 32 hex digits of a figaro")
		}
	case "sha256":
		if !shaShape.MatchString(text) {
			wrong("64 hex digits")
		}
	case "name":
		if !refShape.MatchString(text) {
			wrong("@form#id")
		}
	case "ref":
		if !refShape.MatchString(text) {
			wrong("@form#id")
			return
		}
		c.resolve(at, field, text)
	case "time":
		if _, ok := clock(value); !ok {
			wrong("a time such as 2026-01-02T15:04:05Z")
		}
	case "enum":
		if names := c.spec.names(f.Of); !slices.Contains(names, text) {
			stored := make([]string, len(names))
			for i, name := range names {
				stored[i] = enumName(name)
			}
			wrong("one of " + strings.Join(stored, ", ") + odd(value))
		}
	case "short":
		if strings.TrimSpace(text) == "" || strings.ContainsFunc(text, unicode.IsControl) || utf8.RuneCountInString(text) > c.spec.Limits.Short {
			wrong(fmt.Sprintf("one line of at most %d letters", c.spec.Limits.Short))
		}
	case "line":
		if strings.TrimSpace(text) == "" || strings.ContainsFunc(text, unicode.IsControl) {
			wrong("one line, not empty")
		}
		if len(text) > c.spec.Limits.Title {
			c.addField("too_long", at, field, "%d bytes, the limit is %d", len(text), c.spec.Limits.Title)
		}
	case "blob_text":
		if !isText || strings.TrimSpace(text) == "" {
			wrong("a text, not empty")
		}
		if size := encodedSize(text); size > c.spec.Limits.Blob {
			c.addField("too_long", at, field, "%d bytes, the limit is %d", size, c.spec.Limits.Blob)
		}
	case "text":
		if ref := asObject(value); ref != nil {
			c.shape(at, field+".", "blob_ref", ref, now)
			c.blob(at, field, ref)
			return
		}
		if !isText || strings.TrimSpace(text) == "" {
			wrong("a text, not empty, or a blob")
		}
		if len(text) > c.spec.Limits.Text {
			c.addField("too_long", at, field, "%d bytes, the limit is %d: put it in a blob", len(text), c.spec.Limits.Text)
		}
	case "object":
		body := asObject(value)
		if body == nil {
			wrong("an object")
			return
		}
		c.shape(at, field+".", f.Of, body, now)
	case "list":
		items, ok := value.([]any)
		if !ok {
			wrong("a list")
			return
		}
		if f.Required && len(items) == 0 {
			wrong("at least one")
		}
		for _, item := range items {
			c.value(at, path, Field{Name: f.Name, Kind: f.Of}, item, now)
		}
	case "map":
		body := asObject(value)
		if body == nil {
			wrong("an object with ids as keys")
			return
		}
		for _, key := range sorted(body) {
			if !idShape.MatchString(key) {
				wrong("ids as keys, not " + key)
			}
			entry := asObject(body[key])
			switch {
			case entry == nil:
				wrong("an object under " + key)
			case f.Of != "child":
				c.shape(at, field+"."+key+".", f.Of, entry, now)
			case entry["form"] != nil:
				c.shape(at, field+"."+key+".", "pointer", entry, now)
			}
		}
	default:
		wrong("a kind this validator knows, not " + f.Kind)
	}
}

func odd(value any) string {
	text, isText := value.(string)
	if text = strings.TrimPrefix(text, strange); !isText || text == "" || len(text) > 40 || strings.ContainsFunc(text, unicode.IsControl) {
		return ""
	}
	return fmt.Sprintf(", not %q", text)
}

func article(name string) string {
	if strings.ContainsAny(name[:1], "aeiou") {
		return "an " + name
	}
	return "a " + name
}

func (c *checker) blob(at, field string, ref object) {
	form, _ := ref["blob"].(string)
	if !formShape.MatchString(form) {
		return
	}
	if c.world[form] == nil {
		c.missing[form] = true
		return
	}
	text, ok := asObject(c.world[form][c.spec.BlobKey])["text"].(string)
	if !ok {
		c.addField("dangling", at, field, "%s holds no text", form)
		return
	}
	sum := sha256.Sum256([]byte(text))
	if ref["sha256"] != hex.EncodeToString(sum[:]) || ref["bytes"] != float64(len(text)) {
		c.addField("blob_changed", at, field, "%s has %d bytes and sha256 %x", form, len(text), sum)
	}
}

func (c *checker) exists(ref string) (found, readable bool) {
	form, id, _ := strings.Cut(ref, "#")
	if c.world[form] == nil {
		return false, false
	}
	body := asObject(c.world[form][c.spec.FormKey])
	return body["id"] == id || asObject(body["children"])[id] != nil, true
}

func (c *checker) resolve(at, field, ref string) {
	found, readable := c.exists(ref)
	if !readable {
		c.missing[ref] = true
	} else if !found {
		c.addField("dangling", at, field, "there is no %s", ref)
	}
}

func (c *checker) find(ref string) *node {
	for range len(c.moved) + 1 {
		to, ok := c.moved[ref]
		if !ok {
			break
		}
		ref = to
	}
	return c.nodes[ref]
}

func (c *checker) childrenOf(n *node) []*node {
	form, _, _ := strings.Cut(n.ref, "#")
	var out []*node
	if n.inline {
		return nil
	}
	for _, key := range sorted(asObject(n.body["children"])) {
		if child := c.find(form + "#" + key); child != nil && !c.signs[form+"#"+key] {
			out = append(out, child)
		}
	}
	return out
}

func (c *checker) isCopy(n *node) (copied bool, instead string) {
	form, id, _ := strings.Cut(n.ref, "#")
	up, _, _ := strings.Cut(n.parent, "#")
	parent := asObject(c.world[up][c.spec.FormKey])
	if n.inline || parent == nil || asObject(asObject(parent["children"])[id])["form"] == form {
		return false, ""
	}
	if right := c.find(up + "#" + id); right != nil {
		instead = right.ref
	}
	return true, instead
}

func retired(body object, id string) bool {
	closing := asObject(body["close"])
	return closing["result"] == "superseded" && strings.HasSuffix(text(closing["superseded_by"]), "#"+id)
}

func (c *checker) links(n *node) {
	form, id, _ := strings.Cut(n.ref, "#")
	if !n.inline && n.parent != "" {
		up, _, _ := strings.Cut(n.parent, "#")
		if found, _ := c.exists(n.parent); found {
			if to := asObject(asObject(asObject(c.world[up][c.spec.FormKey])["children"])[id]); to["form"] != form || to["moved"] == true {
				c.add("lost_link", n.ref, "its parent %s does not point to it", n.parent)
			}
		}
	}
	for _, key := range sorted(asObject(n.body["children"])) {
		to, moved := c.moved[form+"#"+key]
		if n.inline || !moved {
			continue
		}
		if found, readable := c.exists(to); !readable {
			c.missing[to] = true
		} else if !found {
			c.addField("dangling", n.ref, "children."+key, "there is no %s", to)
		} else if !c.signs[form+"#"+key] && (c.nodes[to] == nil || c.nodes[to].parent != n.ref) {
			c.add("lost_link", n.ref, "its child %s does not name it as parent", to)
		}
	}
	closed := n.body["state"] == "closed"
	done := asObject(n.body["close"])["result"] == "done"
	var newest *node
	for _, child := range c.childrenOf(n) {
		if closed && child.body["state"] != "closed" {
			c.add("open_child", n.ref, "%s is still open", child.ref)
		}
		finished := asObject(child.body["close"])["result"] == "done"
		if child.body["type"] != "review" || child.body["state"] == "closed" && !finished {
			continue
		}
		if same(worker(child.body), worker(n.body)) {
			c.add("own_review", child.ref, "its reader is who works on %s", n.ref)
		}
		if finished && (newest == nil || askedAt(child.body).After(askedAt(newest.body))) {
			newest = child
		}
	}
	if closed && done && newest != nil && newest.body["verdict"] == "changes" {
		c.add("review_not_passed", n.ref, "%s asks for changes", newest.ref)
	}
}

func (c *checker) waitsFor(n *node) []*node {
	out := c.childrenOf(n)
	after, _ := n.body["after"].([]any)
	for _, ref := range append(slices.Clone(after), asObject(n.body["close"])["superseded_by"]) {
		text, _ := ref.(string)
		if to := c.find(text); to != nil {
			out = append(out, to)
		}
	}
	return out
}

func (c *checker) rings() {
	const visiting, finished = 1, 2
	mark := map[*node]int{}
	var path []string
	var visit func(*node)
	visit = func(n *node) {
		mark[n] = visiting
		path = append(path, n.ref)
		for _, next := range c.waitsFor(n) {
			switch mark[next] {
			case visiting:
				ring := path[slices.Index(path, next.ref):]
				c.add("cycle", next.ref, "%s", strings.Join(append(slices.Clone(ring), next.ref), " waits for "))
			case 0:
				visit(next)
			}
		}
		path = path[:len(path)-1]
		mark[n] = finished
	}
	for _, ref := range sorted(c.nodes) {
		if mark[c.nodes[ref]] == 0 {
			visit(c.nodes[ref])
		}
	}
}

func worker(body object) object {
	if claim := asObject(body["claim"]); claim != nil {
		return asObject(claim["by"])
	}
	closing := asObject(body["close"])
	if by := asObject(closing["work_by"]); by != nil {
		return by
	}
	return asObject(closing["by"])
}

func same(a, b object) bool {
	for _, key := range []string{"figaro", "person"} {
		if text, _ := a[key].(string); text != "" && a[key] == b[key] {
			return true
		}
	}
	return sameRole(asObject(a["role"]), asObject(b["role"]))
}

func sameRole(a, b object) bool {
	form := text(a["form"])
	return form != "" && form == text(b["form"])
}

func askedAt(body object) time.Time {
	at, _ := clock(asObject(body["asked"])["at"])
	return at
}

func clock(value any) (time.Time, bool) {
	text, _ := value.(string)
	at, err := time.Parse(time.RFC3339, text)
	return at, err == nil && at.Location() == time.UTC
}

func asObject(value any) object {
	body, _ := value.(object)
	return body
}

func encodedSize(value any) int {
	var out bytes.Buffer
	e := json.NewEncoder(&out)
	e.SetEscapeHTML(false)
	if e.Encode(value) != nil {
		return 0
	}
	return out.Len() - 1
}

func sorted[V any](m map[string]V) []string {
	return slices.Sorted(maps.Keys(m))
}

func conditions(only map[string][]string) string {
	var out []string
	for _, key := range sorted(only) {
		out = append(out, key+" "+strings.Join(only[key], " or "))
	}
	return strings.Join(out, ", ")
}
