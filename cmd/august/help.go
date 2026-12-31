package main

import (
	"flag"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/jack-work/august"
)

func overview() string {
	var b strings.Builder
	b.WriteString("august: work orders on figaro forms\n\nusage: august <command> [flags]\n\n")
	for _, v := range verbs {
		first, _, _ := strings.Cut(v.say, "\n")
		fmt.Fprintf(&b, "  %-9s %s\n", v.name, first)
	}
	b.WriteString(`
An issue is named @form#id, or @form for the issue the form holds.
august help <command> has the flags and an example. Every command takes --json.

exit: 0 done, 1 failed, 2 used wrongly, 3 the spec does not allow it or breaks were found,
      4 others kept writing the same form, 5 no such issue,
      6 done, and an issue it shows breaks the spec: each break is named with its issue and field
`)
	return b.String()
}

func (v *verb) help(c *call) string {
	var b strings.Builder
	fmt.Fprintf(&b, "usage: august %s\n\n%s\n\nexample:\n  %s\n\nflags:\n", v.synopsis, v.say, v.example)
	c.flags.VisitAll(func(f *flag.Flag) {
		fmt.Fprintf(&b, "  --%-14s %s", f.Name, f.Usage)
		if f.DefValue != "" && f.DefValue != "false" && f.DefValue != "0" {
			fmt.Fprintf(&b, " (default %s)", f.DefValue)
		}
		b.WriteString("\n")
	})
	return b.String()
}

func page(v august.View) string {
	var b strings.Builder
	get := func(from any, key string) any { body, _ := from.(map[string]any); return body[key] }
	text := func(value any) string {
		if form, ok := get(value, "blob").(string); ok {
			if said, ok := v.Texts[form]; ok {
				return said
			}
			return "(the text is on " + form + ", which was not read)"
		}
		said, _ := value.(string)
		return said
	}
	section := func(value any, title string, entry func(map[string]any) string) {
		body, _ := value.(map[string]any)
		if len(body) == 0 {
			return
		}
		fmt.Fprintf(&b, "\n%s\n", title)
		keys := slices.SortedFunc(maps.Keys(body), func(x, y string) int {
			return strings.Compare(fmt.Sprint(get(body[x], "at"), x), fmt.Sprint(get(body[y], "at"), y))
		})
		for _, key := range keys {
			one, _ := body[key].(map[string]any)
			fmt.Fprintf(&b, "  %v  %s: %s\n", one["at"], name(one), entry(one))
		}
	}
	shown := func(proof any) string {
		out := fmt.Sprintf("%v: %s", get(proof, "kind"), text(get(proof, "value")))
		for _, key := range []string{"where", "option"} {
			if more := get(proof, key); more != nil {
				out += fmt.Sprintf(" (%s: %v)", key, more)
			}
		}
		return out
	}

	i := v.Issue
	fmt.Fprintf(&b, "%s\n\n%s\n\n", line(v), text(i["text"]))
	fmt.Fprintf(&b, "asked by %s at %v", name(i["asked"]), get(i["asked"], "at"))
	if who := get(i["asked"], "for"); who != nil {
		fmt.Fprintf(&b, " for %v", who)
	}
	b.WriteString("\n")
	if from := get(i["carried"], "from"); from != nil {
		fmt.Fprintf(&b, "carried over from %v by %s\n", from, name(i["carried"]))
	}
	for _, key := range []string{"parent", "after", "not_before", "subject", "answerer", "options"} {
		if i[key] != nil {
			fmt.Fprintf(&b, "%s: %v\n", key, i[key])
		}
	}
	if short := v.Beside["short"]; short != nil {
		fmt.Fprintf(&b, "in short: %v\n", short)
	}
	if about := v.Beside["about"]; about != nil {
		fmt.Fprintf(&b, "about: %v\n", about)
	}
	if v.Beside["owner"] != nil {
		fmt.Fprintf(&b, "the role %s stands behind it\n", roleName(i["owner"]))
	}
	if told := v.Beside["delivered"]; told != nil {
		fmt.Fprintf(&b, "%v was told at %v\n", get(told, "to"), get(told, "at"))
	}
	if i["offered"] != nil {
		fmt.Fprintf(&b, "in review, to be read is %s\n", shown(i["offered"]))
	} else if until := get(i["claim"], "until"); until != nil {
		fmt.Fprintf(&b, "claimed until %v\n", until)
	}
	if closing := i["close"]; closing != nil {
		fmt.Fprintf(&b, "closed by %s: %v, %s\n", name(closing), get(closing, "result"), shown(get(closing, "proof")))
		if by := name(map[string]any{"by": get(closing, "work_by")}); by != "" {
			fmt.Fprintf(&b, "the work of %s\n", by)
		}
		if by := get(closing, "superseded_by"); by != nil {
			fmt.Fprintf(&b, "superseded by %v\n", by)
		}
	}
	if i["verdict"] != nil {
		fmt.Fprintf(&b, "verdict: %v\n", i["verdict"])
	}
	if len(v.Children) > 0 {
		b.WriteString("\nchildren\n")
		for _, child := range v.Children {
			fmt.Fprintf(&b, "  %s\n", line(child))
		}
	}
	section(i["praxis"], "praxis", func(one map[string]any) string { return shown(one["evidence"]) })
	section(i["comments"], "comments", func(one map[string]any) string { return text(one["text"]) })
	return b.String()
}
