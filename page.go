package august

import (
	"fmt"
	"strings"
)

func (s *Spec) Page() string {
	var b strings.Builder
	table := func(title string, head ...string) func(...string) {
		fmt.Fprintf(&b, "\n## %s\n\n| %s |\n|%s\n", title, strings.Join(head, " | "), strings.Repeat("---|", len(head)))
		return func(cells ...string) { fmt.Fprintf(&b, "| %s |\n", strings.Join(cells, " | ")) }
	}

	row := table("The fields of an issue", "field", "what", "there", "changed by")
	for _, f := range s.Shapes["issue"] {
		row("`"+f.Name+"`", f.Say+s.choices(f), presence(f), s.changed(f))
	}
	row = table("Types", "type", "means", "done is proved by")
	for _, t := range s.Types {
		row(t.Name, t.Say, strings.Join(s.proofsOf(t.Name, "done"), ", "))
	}
	row = table("States", "state", "means")
	for _, n := range s.States {
		row(n.Name, n.Say)
	}
	row = table("Actions", "action", "from", "to", "by", "means")
	for _, a := range s.Actions {
		to := a.To
		if to == "" {
			to = "same"
		}
		say := a.Say
		if len(a.Results) > 0 {
			say += " (" + strings.Join(a.Results, ", ") + ")"
		}
		if len(a.Types) > 0 {
			say += "; only a " + strings.Join(a.Types, ", ")
		}
		row(a.Name, strings.Join(a.From, ", "), to, strings.Join(a.By, ", "), say)
	}
	row = table("Who", "party", "is")
	for _, n := range s.Parties {
		row(n.Name, n.Say)
	}
	row = table("Results", "result", "means", "proof")
	for _, r := range s.Results {
		row(r.Name, r.Say, strings.Join(r.Proofs, ", "))
	}
	row = table("Limits", "limit", "value")
	for _, l := range []struct {
		name string
		n    int
	}{
		{"a title and every other single line, bytes", s.Limits.Title},
		{"the title in short, letters", s.Limits.Short},
		{"a title above this is warned of, letters", s.Limits.Advised},
		{"a text before it becomes a blob, bytes", s.Limits.Text},
		{"one inline item, bytes", s.Limits.Inline},
		{"all inline items of a parent, bytes", s.Limits.InlineTotal},
		{"one issue with all it carries, bytes", s.Limits.Issue},
		{"one blob, bytes", s.Limits.Blob},
		{"a claim, hours", s.Limits.ClaimHours},
		{"a claim carried over from an old entry, hours", s.Limits.CarriedHours},
		{"a closed issue in the index, days", s.Limits.IndexDays},
	} {
		row(l.name, fmt.Sprint(l.n))
	}
	row = table("The smaller shapes", "shape", "field", "what", "there")
	for _, shape := range []string{"role", "actor", "asked", "claim", "close", "proof", "praxis", "comment", "pointer", "blob_ref", "blob", "carried", "index", "entry"} {
		for _, f := range s.Shapes[shape] {
			row(shape, "`"+f.Name+"`", f.Say+s.choices(f), presence(f))
		}
	}
	row = table("What the validator names", "break", "seen in", "means")
	for _, c := range s.Checks {
		when := "a form"
		switch c.When {
		case "change":
			when = "a change"
		case "note", "all":
			when = "a note"
		}
		row("`"+c.Name+"`", when, c.Say)
	}
	return b.String()
}

func (s *Spec) choices(f Field) string {
	if f.Kind != "enum" {
		return ""
	}
	return ": " + strings.Join(s.names(f.Of), ", ")
}

func presence(f Field) string {
	when := conditions(f.Only)
	switch {
	case f.Required && when == "":
		return "always"
	case f.Required:
		return "always with " + when
	case when == "":
		return "may be"
	}
	return "may be, with " + when
}

func (s *Spec) changed(f Field) string {
	if f.Change != nil {
		return strings.Join(f.Change.By, ", ") + "; while " + strings.Join(f.Change.In, " or ")
	}
	var by []string
	for _, a := range s.Actions {
		for _, name := range a.Writes {
			if name == f.Name {
				by = append(by, a.Name)
			}
		}
	}
	if len(by) == 0 {
		return "never"
	}
	return "only by: " + strings.Join(by, ", ")
}
