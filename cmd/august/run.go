package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jack-work/august"
)

var version = "dev"

const (
	exitFailed  = 1
	exitUsage   = 2
	exitRefused = 3
	exitMoved   = 4
	exitMissing = 5
	exitBroken  = 6
)

const longest = 2 * time.Minute

type app struct {
	forms  func(person string) august.Forms
	figaro string
	user   string
	now    func() time.Time
	newID  func() string
	read   func(path string, in io.Reader) ([]byte, error)
	in     io.Reader
	out    io.Writer
	err    io.Writer
}

type usage struct{ said string }

func (u usage) Error() string { return u.said }

func badUse(format string, args ...any) error { return usage{fmt.Sprintf(format, args...)} }

type call struct {
	*app
	verb    *verb
	flags   *flag.FlagSet
	args    []string
	json    bool
	endless bool
	as      string
	person  string
	desk    *august.Desk
	do      func(context.Context) error
}

func run(ctx context.Context, a *app, args []string) int {
	if len(args) == 0 {
		fmt.Fprint(a.err, overview())
		return exitUsage
	}
	switch args[0] {
	case "-h", "--help", "help":
		if len(args) > 1 {
			if v := verbNamed(args[1]); v != nil {
				fmt.Fprint(a.out, v.help(newCall(a, v)))
				return 0
			}
			fmt.Fprintf(a.err, "august: there is no command %q\n", args[1])
			return exitUsage
		}
		fmt.Fprint(a.out, overview())
		return 0
	case "--version", "version":
		fmt.Fprintln(a.out, "august", version)
		return 0
	}
	v := verbNamed(args[0])
	if v == nil {
		fmt.Fprintf(a.err, "august: there is no command %q; august help lists them\n", args[0])
		return exitUsage
	}
	c := newCall(a, v)
	if err := c.parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fmt.Fprint(a.out, v.help(newCall(a, v)))
			return 0
		}
		return c.fail(err)
	}
	if err := c.open(); err != nil {
		return c.fail(err)
	}
	if err := c.nameWhole(ctx); err != nil {
		return c.fail(err)
	}
	if !c.endless {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, longest)
		defer cancel()
	}
	if err := c.do(ctx); err != nil {
		return c.fail(err)
	}
	return 0
}

func newCall(a *app, v *verb) *call {
	c := &call{app: a, verb: v, flags: flag.NewFlagSet(v.name, flag.ContinueOnError)}
	c.flags.SetOutput(io.Discard)
	c.flags.BoolVar(&c.json, "json", false, "print JSON")
	if v.writes {
		c.flags.StringVar(&c.as, "as", "", "the role you act for, when you hold several")
		c.flags.StringVar(&c.person, "person", "", "who you are at a terminal (default: your user name)")
	}
	c.do = v.define(c)
	return c
}

func (c *call) parse(args []string) error {
	for {
		if err := c.dashValue(args); err != nil {
			return err
		}
		if err := c.flags.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return err
			}
			return badUse("%s", c.flagError(err))
		}
		ended := len(args) > c.flags.NArg() && args[len(args)-c.flags.NArg()-1] == "--"
		args = c.flags.Args()
		if len(args) == 0 || ended {
			c.args = append(c.args, args...)
			break
		}
		c.args = append(c.args, args[0])
		args = args[1:]
	}
	if len(c.args) < c.verb.least || c.verb.most >= 0 && len(c.args) > c.verb.most {
		return badUse("usage: august %s", c.verb.synopsis)
	}
	return nil
}

var unknownFlag = regexp.MustCompile(`^flag provided but not defined: (-[a-z-]{1,24})$`)

func (c *call) flagError(err error) string {
	if m := unknownFlag.FindStringSubmatch(err.Error()); m != nil {
		return fmt.Sprintf("there is no flag -%s here; august help %s lists them", m[1], c.verb.name)
	}
	return fmt.Sprintf("a flag or its value does not read; august help %s lists them", c.verb.name)
}

func (c *call) dashValue(args []string) error {
	for i := 0; i+1 < len(args); i++ {
		name := strings.TrimLeft(args[i], "-")
		if args[i] == "--" || name == args[i] {
			return nil
		}
		f := c.flags.Lookup(name)
		if f == nil {
			continue
		}
		if b, ok := f.Value.(interface{ IsBoolFlag() bool }); ok && b.IsBoolFlag() {
			continue
		}
		if len(args[i+1]) > 1 && strings.HasPrefix(args[i+1], "-") {
			return badUse("--%s wants a value, and what follows begins with a dash; write --%s=... if that is the value", name, name)
		}
		i++
	}
	return nil
}

func (c *call) open() error {
	if c.person != "" && c.figaro != "" {
		return badUse("--person is for a person at a terminal, and this is figaro %s", c.figaro)
	}
	if c.person == "" {
		c.person = c.user
	}
	s, err := august.Load()
	if err != nil {
		return err
	}
	c.desk = &august.Desk{Spec: s, Forms: c.forms(c.person), Now: c.now, NewID: c.newID, As: c.as}
	return nil
}

func (c *call) fail(err error) int {
	code := exitFailed
	var refused *august.Refused
	var use usage
	var breaks []august.Break
	var unreadable *august.Broken
	switch {
	case errors.As(err, new(broken)):
		code = exitBroken
	case errors.As(err, &unreadable):
		code, breaks = exitRefused, unreadable.Breaks
	case errors.As(err, &use), errors.Is(err, august.ErrInput):
		code = exitUsage
	case errors.As(err, new(found)):
		code = exitRefused
	case errors.As(err, &refused):
		code, breaks = exitRefused, refused.Breaks
	case errors.Is(err, august.ErrSecret):
		code = exitRefused
	case errors.Is(err, august.ErrMoved):
		code = exitMoved
	case errors.Is(err, august.ErrNoForm), errors.Is(err, august.ErrNoIssue):
		code = exitMissing
	}
	if c.json && !errors.As(err, new(found)) && !errors.As(err, new(broken)) {
		c.print(map[string]any{"error": err.Error(), "exit": code, "breaks": breaks})
	}
	fmt.Fprintf(c.err, "august %s: %v\n", c.verb.name, err)
	return code
}

func (c *call) print(v any) {
	e := json.NewEncoder(c.out)
	e.SetEscapeHTML(false)
	e.SetIndent("", "  ")
	if err := e.Encode(v); err != nil {
		fmt.Fprintln(c.err, "august:", err)
	}
}

func (c *call) told(ctx context.Context, ref string, err error) error {
	if err != nil {
		return err
	}
	c.behind()
	v, err := c.desk.Show(ctx, ref)
	if err != nil {
		return fmt.Errorf("it is written, %s, and does not read: %w", ref, err)
	}
	if c.json {
		c.print(c.desk.Spec.EncodeView(v))
	} else {
		fmt.Fprintln(c.out, line(v))
	}
	return c.whole(v)
}

var shortRef = regexp.MustCompile(`^@[0-9a-f]{8}(#[0-9a-f]{12})?$`)

func (c *call) nameWhole(ctx context.Context) error {
	var failed error
	whole := func(said string) string {
		if !shortRef.MatchString(said) || failed != nil {
			return said
		}
		full, err := c.desk.Full(ctx, said)
		failed = err
		return full
	}
	for i := range c.args {
		c.args[i] = whole(c.args[i])
	}
	c.flags.Visit(func(f *flag.Flag) {
		if many, ok := f.Value.(*words); ok {
			for i := range *many {
				(*many)[i] = whole((*many)[i])
			}
		} else if said := f.Value.String(); shortRef.MatchString(said) {
			failed = errors.Join(failed, f.Value.Set(whole(said)))
		}
	})
	return failed
}

type broken int

func (n broken) Error() string {
	return fmt.Sprintf("done; breaks of the spec, named above with issue and field: %d", int(n))
}

func (c *call) whole(views ...august.View) error {
	told := map[august.Break]bool{}
	for _, v := range views {
		for _, one := range append([]august.View{v}, v.Children...) {
			for _, b := range one.Broken {
				if !told[b] {
					fmt.Fprintf(c.err, "broken: %s  %s  %s\n", one.Ref, b.Rule, b.Say)
				}
				told[b] = true
			}
		}
	}
	if len(told) > 0 {
		return broken(len(told))
	}
	return nil
}

func (c *call) behind() {
	for _, err := range c.desk.Behind {
		fmt.Fprintln(c.err, "note: the issue is written,", err)
	}
}

type words []string

func (w *words) String() string     { return strings.Join(*w, ", ") }
func (w *words) Set(s string) error { *w = append(*w, s); return nil }

type said struct{ text, file string }

func (s *said) define(c *call, name, what string) {
	c.flags.StringVar(&s.text, name, "", what)
	c.flags.StringVar(&s.file, name+"-file", "", "the same out of a file, - is standard input")
}

func (s *said) get(c *call, name string) (string, error) {
	if s.file == "" {
		return s.text, nil
	}
	if s.text != "" {
		return "", badUse("--%s or --%s-file, not both", name, name)
	}
	raw, err := c.read(s.file, c.in)
	return strings.TrimSpace(string(raw)), err
}

func proof(flagName, given string) (kind, value string, err error) {
	kind, value, ok := strings.Cut(given, ":")
	if !ok || strings.TrimSpace(value) == "" {
		return "", "", badUse("--%s wants kind:value, such as 'log:path/of.log' or 'reason:one sentence'", flagName)
	}
	return strings.TrimSpace(kind), strings.TrimSpace(value), nil
}

func strict(raw []byte, into any) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(into); err != nil {
		return badUse("the items do not read: %v", err)
	}
	return nil
}

func line(v august.View) string {
	word := func(key string) string { s, _ := v.Issue[key].(string); return s }
	out := []string{v.Ref, v.Standing, v.Urgency, word("type"), strconv.Quote(word("title")), "owner " + ownerName(v)}
	if by := name(v.Issue["claim"]); by != "" && !v.RanOut {
		out = append(out, "held by "+by)
	}
	if offered, _ := v.Issue["offered"].(map[string]any); offered != nil {
		what, _ := offered["value"].(string)
		out = append(out, fmt.Sprintf("to be read: %v %s", offered["kind"], what))
	}
	if len(v.Broken) > 0 {
		out = append(out, "BREAKS THE SPEC")
	}
	if v.CopyOf != "" {
		out = append(out, "A COPY of "+v.CopyOf)
	}
	if v.RanOut {
		out = append(out, "claim ran out")
	}
	if len(v.BlockedBy) > 0 {
		out = append(out, "blocked by "+strings.Join(v.BlockedBy, " "))
	}
	if len(v.WaitsFor) > 0 {
		out = append(out, "waits for "+strings.Join(v.WaitsFor, " "))
	}
	if who := word("answerer"); who != "" && v.Standing != "closed" {
		out = append(out, "waits for the answer of "+who)
	}
	return strings.Join(out, "  ")
}

func name(within any) string {
	body, _ := within.(map[string]any)
	by, _ := body["by"].(map[string]any)
	if role := roleName(by["role"]); role != "" {
		return role
	}
	for _, key := range []string{"person", "figaro"} {
		if s, _ := by[key].(string); s != "" {
			return s
		}
	}
	return ""
}

func ownerName(v august.View) string {
	if single, _ := v.Beside["owner"].(map[string]any); single != nil {
		return fmt.Sprintf("%v (figaro %.8v)", single["name"], single["figaro"])
	}
	return roleName(v.Issue["owner"])
}

func roleName(role any) string {
	body, _ := role.(map[string]any)
	s, _ := body["name"].(string)
	return s
}

func verbNamed(name string) *verb {
	i := slices.IndexFunc(verbs, func(v *verb) bool { return v.name == name })
	if i < 0 {
		return nil
	}
	return verbs[i]
}
