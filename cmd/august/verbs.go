package main

import (
	"context"
	"flag"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jack-work/august"
)

type verb struct {
	name        string
	synopsis    string
	say         string
	example     string
	writes      bool
	least, most int
	define      func(*call) func(context.Context) error
}

var verbs []*verb

func init() {
	verbs = []*verb{
		{name: "new", synopsis: "new --title T --text T [flags]", writes: true,
			say:     "Make an issue on a form of its own.",
			example: "august new --owner 'Mill Lead' --title 'The wheel stops at low water' --text 'Done when it turns through a dry week.' --for miller",
			define:  defineNew},
		{name: "child", synopsis: "child <parent> --title T --text T [flags]", writes: true, least: 1, most: 1,
			say:     "Add one plain item or one review to an issue. To break it up into several, use praxis.",
			example: "august child @form#id --type review --owner 'Mill Reader' --title 'Read the cleaning' --text 'Is the rim clean?' --subject mill/stones.log",
			define:  defineNew},
		{name: "praxis", synopsis: "praxis <issue> --evidence kind:value (--item 'title | text' ... | --items FILE)", writes: true, least: 1, most: 1,
			say: "Break an issue up into children on the evidence of what was found. The evidence stays with the issue; new evidence may bring another praxis.\n" +
				"FILE is a JSON list; an item has title, text and, if wanted, key, type, owner, priority, for, subject, answerer, options, after (keys of items here, or issues), not_before, beside, own.",
			example: "august praxis @form#id --evidence log:mill/first-look.log --in-order --item 'Clean the stones | Done when the rim is bare.' --item 'Mend the sieve | Done when no corn falls through.'",
			define:  definePraxis},
		{name: "show", synopsis: "show <issue>", least: 1, most: 1,
			say:     "Print an issue with its children, comments and long texts.",
			example: "august show @form#id",
			define:  defineShow},
		{name: "list", synopsis: "list [--owner R] [--state S] [--mine] [--answerer P]",
			say:     "List issues, the most urgent first, then the oldest.",
			example: "august list --answerer miller",
			define:  defineList},
		{name: "claim", synopsis: "claim <issue> [--hours N]", writes: true, least: 1, most: 1,
			say:     "Take an issue, or keep one you hold for another term.",
			example: "august claim @form#id",
			define: func(c *call) func(context.Context) error {
				hours := c.flags.Int("hours", 0, "how long (default: as long as the spec allows)")
				return func(ctx context.Context) error {
					if *hours < 0 {
						return badUse("--hours wants a number above 0")
					}
					ref, err := c.desk.Claim(ctx, c.args[0], *hours)
					return c.told(ctx, ref, err)
				}
			}},
		{name: "give-up", synopsis: "give-up <issue> [--comment T]", writes: true, least: 1, most: 1,
			say:     "Hand a claimed issue back.",
			example: "august give-up @form#id --comment 'The mill is locked until Monday.'",
			define: func(c *call) func(context.Context) error {
				comment := c.flags.String("comment", "", "why")
				return func(ctx context.Context) error {
					ref, err := c.desk.GiveUp(ctx, c.args[0], *comment)
					return c.told(ctx, ref, err)
				}
			}},
		{name: "comment", synopsis: "comment <issue> --text T", writes: true, least: 1, most: 1,
			say:     "Say something on an issue. A comment is never changed.",
			example: "august comment @form#id --text 'Seen again at noon.'",
			define: func(c *call) func(context.Context) error {
				var text said
				text.define(c, "text", "what you say")
				return func(ctx context.Context) error {
					words, err := text.get(c, "text")
					if err != nil {
						return err
					}
					ref, err := c.desk.Comment(ctx, c.args[0], words)
					return c.told(ctx, ref, err)
				}
			}},
		{name: "answer", synopsis: "answer <question> --words T --where W [--option O]", writes: true, least: 1, most: 1,
			say:     "Write down what the person said to a question. That closes it.",
			example: "august answer @form#id --words 'Keep it, we may need it.' --where 'Telegram, 5 January 09:10' --option keep",
			define: func(c *call) func(context.Context) error {
				var text said
				text.define(c, "words", "his words")
				where := c.flags.String("where", "", "where and when he said it")
				option := c.flags.String("option", "", "the option he chose")
				return func(ctx context.Context) error {
					words, err := text.get(c, "words")
					if err != nil {
						return err
					}
					ref, err := c.desk.Close(ctx, c.args[0], august.Closing{Result: "done", Proof: "answer", Value: words, Where: *where, Option: *option})
					return c.told(ctx, ref, err)
				}
			}},
		{name: "review", synopsis: "review <issue> --proof kind:value [--comment T]", writes: true, least: 1, most: 1,
			say:     "Your work is done: give it to be read. The claim stands still until a reader closes the issue or sends it back.",
			example: "august review @form#id --proof 'commit:mill/stones 1111111'",
			define: func(c *call) func(context.Context) error {
				given := c.flags.String("proof", "", "what is to be read: commit:, log: or page: and the thing")
				comment := c.flags.String("comment", "", "what the reader has to know")
				return func(ctx context.Context) error {
					kind, value, err := proof("proof", *given)
					if err != nil {
						return err
					}
					ref, err := c.desk.Review(ctx, c.args[0], kind, value, *comment)
					return c.told(ctx, ref, err)
				}
			}},
		{name: "send-back", synopsis: "send-back <issue> --why T", writes: true, least: 1, most: 1,
			say:     "Return an issue in review to its holder, who has it for another term. Its holder may take it back so without a word.",
			example: "august send-back @form#id --why 'The rim still has grit.'",
			define: func(c *call) func(context.Context) error {
				why := c.flags.String("why", "", "what is not right yet")
				return func(ctx context.Context) error {
					ref, err := c.desk.SendBack(ctx, c.args[0], *why)
					return c.told(ctx, ref, err)
				}
			}},
		{name: "close", synopsis: "close <issue> --result R [--proof kind:value] [--verdict V] [--superseded-by I]", writes: true, least: 1, most: 1,
			say:     "End an issue: done by its holder, passed by who read it, or taken out undone by its asker, its owner or the holder of its parent.\nWhat its holder gave to be read is the proof of a pass, unless you name another.",
			example: "august close @form#id --result done --proof log:mill/stones.log",
			define:  defineClose},
		{name: "reopen", synopsis: "reopen <issue> --why T", writes: true, least: 1, most: 1,
			say:     "Open a closed issue again, with a comment that says why.",
			example: "august reopen @form#id --why 'It stopped again.'",
			define: func(c *call) func(context.Context) error {
				why := c.flags.String("why", "", "what was found")
				return func(ctx context.Context) error {
					ref, err := c.desk.Reopen(ctx, c.args[0], *why)
					return c.told(ctx, ref, err)
				}
			}},
		{name: "edit", synopsis: "edit <issue> [flags]", writes: true, least: 1, most: 1,
			say:     "Change what the spec lets you change; an empty value takes after, options or not-before away.",
			example: "august edit @form#id --priority now",
			define:  defineEdit},
		{name: "move", synopsis: "move <issue> --under <issue>", writes: true, least: 1, most: 1,
			say:     "Hang an issue under another one. It keeps its id, its claim and whether it blocks; one that had no parent does not block the new one.\nThe name that is printed is the one to use; old names still lead to it. Stopped in the middle, the same command finishes it.",
			example: "august move @form#id --under @other#id",
			define: func(c *call) func(context.Context) error {
				under := c.flags.String("under", "", "the issue it shall hang under")
				return func(ctx context.Context) error {
					if *under == "" {
						return badUse("--under wants the issue it shall hang under")
					}
					m, err := c.desk.Move(ctx, c.args[0], *under)
					if err != nil {
						return err
					}
					if c.json {
						return c.toldMoved(ctx, m)
					}
					if err := c.told(ctx, m.Ref, nil); err != nil || m.From == "" {
						return err
					}
					free := "which still waits for something"
					if m.FromIsFree {
						free = "which waits for nothing now"
					}
					fmt.Fprintf(c.out, "it hung under %s, %s\n", m.From, free)
					return nil
				}
			}},
		{name: "move-out", synopsis: "move-out <item>", writes: true, least: 1, most: 1,
			say:     "Give an inline item a form of its own. It keeps its id, and its old name still leads to it.",
			example: "august move-out @form#id",
			define: func(c *call) func(context.Context) error {
				return func(ctx context.Context) error {
					ref, err := c.desk.MoveOut(ctx, c.args[0])
					return c.told(ctx, ref, err)
				}
			}},
		{name: "repair", synopsis: "repair <issue>", writes: true, least: 1, most: 1,
			say:     "Link an issue to the parent it names, when the parent does not point to it: what a stop between two writes leaves behind.",
			example: "august repair @form",
			define: func(c *call) func(context.Context) error {
				return func(ctx context.Context) error {
					ref, err := c.desk.Repair(ctx, c.args[0])
					return c.told(ctx, ref, err)
				}
			}},
		{name: "deliver", synopsis: "deliver <question>", least: 1, most: 1,
			say:     "Tell the asker of a question how it ended, once: today's holder of the role, or the single figaro. If nobody is there it waits.",
			example: "august deliver @form#id",
			define:  defineDeliver},
		{name: "validate", synopsis: "validate [<issue> ...]", most: -1,
			say:     "Name every break of the spec, in the forms and in their history. Without an issue: all of them.",
			example: "august validate @form",
			define:  defineValidate},
		{name: "index", synopsis: "index [--owner R] [--repair | --make]", writes: true,
			say:     "Compare the index form of a role with its issues; without --owner, of every role that has one.",
			example: "august index --owner 'Mill Lead' --repair",
			define:  defineIndex},
		{name: "convert", synopsis: "convert --from @form --table FILE [--write]", writes: true,
			say:     "Show what the entries of an old queue become, and what of them finds no place. Only --write makes the issues; the old entries stay as they are.\n" + tableHelp,
			example: "august convert --from @form --table names.json",
			define:  defineConvert},
		{name: "spec", synopsis: "spec",
			say:     "Print the spec: fields, states, actions, limits and rules.",
			example: "august spec",
			define: func(c *call) func(context.Context) error {
				return func(context.Context) error {
					if c.json {
						c.print(c.desk.Spec)
					} else {
						fmt.Fprint(c.out, "# August: the spec of a work order\n"+c.desk.Spec.Page())
					}
					return nil
				}
			}},
	}
}

func (c *call) toldMoved(ctx context.Context, m august.Moved) error {
	c.behind()
	v, err := c.desk.Show(ctx, m.Ref)
	if err != nil {
		return fmt.Errorf("it is written, %s, and does not read: %w", m.Ref, err)
	}
	c.print(struct {
		august.View
		From       string `json:"from,omitempty"`
		FromIsFree bool   `json:"from_is_free"`
	}{c.desk.Spec.EncodeView(v), m.From, m.FromIsFree})
	return c.whole(v)
}

func defineNew(c *call) func(context.Context) error {
	var o august.Order
	var text said
	text.define(c, "text", "what is asked, and when it is done")
	c.flags.StringVar(&o.Title, "title", "", "one line")
	c.flags.StringVar(&o.Type, "type", "work", "work, review or question")
	c.flags.StringVar(&o.Short, "short", "", "the title in a few words, at most 40 letters, for a phone")
	c.flags.StringVar(&o.About, "about", "", "the form, the issue or the figaro it is about: @form, @form#id or a figaro's 32 digits")
	owner := "the role that answers for it, by its name or the id of its form, or one single figaro: me or its 32 digits (default: the role you act for, else you)"
	if c.verb.name == "child" {
		owner = "the role that answers for it (default: the parent's)"
		c.flags.BoolVar(&o.Beside, "beside", false, "the parent's work goes on while it is open")
		c.flags.BoolVar(&o.Own, "own", false, "on a form of its own, also when it is small")
	}
	c.flags.StringVar(&o.Owner, "owner", "", owner)
	c.flags.StringVar(&o.Priority, "priority", "next", "now, next or later")
	c.flags.StringVar(&o.For, "for", "", "the person whose wish it is")
	c.flags.StringVar(&o.Subject, "subject", "", "a review: what is to be read")
	c.flags.StringVar(&o.Answerer, "answerer", "", "a question: the person who has to answer")
	c.flags.Var((*words)(&o.Options), "option", "a question: an answer to choose from (repeat it)")
	c.flags.Var((*words)(&o.After), "after", "an issue that must be closed first (repeat it)")
	c.flags.StringVar(&o.NotBefore, "not-before", "", "it is not claimed before this time, such as 2026-01-06T08:00:00Z")
	return func(ctx context.Context) error {
		var err error
		if o.Text, err = text.get(c, "text"); err != nil {
			return err
		}
		if o.Title == "" || o.Text == "" {
			return badUse("--title and --text are needed")
		}
		if c.verb.name == "child" {
			o.Parent = c.args[0]
		}
		ref, err := c.desk.New(ctx, o)
		if letters, most := utf8.RuneCountInString(o.Title), c.desk.Spec.Limits.Advised; err == nil && o.Short == "" && letters > most {
			fmt.Fprintf(c.err, "note: the title has %d letters, and a phone shows about %d: keep it under %d and put the rest in the text, or say it in a few words with august edit '%s' --short\n", letters, c.desk.Spec.Limits.Short, most, ref)
		}
		return c.told(ctx, ref, err)
	}
}

func definePraxis(c *call) func(context.Context) error {
	var f august.Finding
	var plain words
	evidence := c.flags.String("evidence", "", "what was found: commit:, log:, page: or reason: and the thing")
	file := c.flags.String("items", "", "the items as JSON out of a file, - is standard input")
	c.flags.Var(&plain, "item", "one item, 'title | text' (repeat it)")
	c.flags.BoolVar(&f.InOrder, "in-order", false, "each item waits for the one before it")
	return func(ctx context.Context) error {
		var err error
		if f.Proof, f.Value, err = proof("evidence", *evidence); err != nil {
			return err
		}
		var items []august.Order
		if *file != "" {
			raw, err := c.read(*file, c.in)
			if err != nil {
				return err
			}
			if err := strict(raw, &items); err != nil {
				return err
			}
		}
		for _, one := range plain {
			title, text, _ := strings.Cut(one, "|")
			items = append(items, august.Order{Title: strings.TrimSpace(title), Text: strings.TrimSpace(text)})
		}
		if len(items) == 0 {
			return badUse("a praxis makes children: --item 'title | text', or --items FILE")
		}
		for i, o := range items {
			if o.Title == "" || o.Text == "" {
				return badUse("item %d wants a title and a text", i+1)
			}
		}
		ref, err := c.desk.Praxis(ctx, c.args[0], f, items)
		if err != nil {
			return err
		}
		c.behind()
		return c.tree(ctx, ref)
	}
}

func (c *call) tree(ctx context.Context, ref string) error {
	v, err := c.desk.Show(ctx, ref)
	if err != nil {
		return err
	}
	if c.json {
		c.print(c.desk.Spec.EncodeView(v))
		return c.whole(v)
	}
	fmt.Fprintln(c.out, line(v))
	for _, child := range v.Children {
		fmt.Fprintln(c.out, "  "+line(child))
	}
	return c.whole(v)
}

func defineShow(c *call) func(context.Context) error {
	return func(ctx context.Context) error {
		v, err := c.desk.Show(ctx, c.args[0])
		if err != nil {
			return err
		}
		if c.json {
			c.print(c.desk.Spec.EncodeView(v))
		} else {
			fmt.Fprint(c.out, page(v))
		}
		return c.whole(v)
	}
}

func defineList(c *call) func(context.Context) error {
	var f august.Filter
	c.flags.StringVar(&f.Owner, "owner", "", "only of this role, or of one figaro: me or its 32 digits")
	c.flags.StringVar(&f.Standing, "state", "open", "new, claimed, review, closed, open or all")
	c.flags.StringVar(&f.Answerer, "answerer", "", "only questions to this person")
	c.flags.BoolVar(&f.Mine, "mine", false, "only what you hold")
	return func(ctx context.Context) error {
		switch f.Standing {
		case "new", "claimed", "review", "closed", "open", "all":
		default:
			return badUse("--state is new, claimed, review, closed, open or all, not %q", f.Standing)
		}
		l, err := c.desk.List(ctx, f)
		if err != nil {
			return err
		}
		if c.json {
			for i, v := range l.Issues {
				l.Issues[i] = c.desk.Spec.EncodeView(v)
			}
			c.print(l)
			return c.whole(l.Issues...)
		}
		for _, v := range l.Issues {
			fmt.Fprintln(c.out, line(v))
		}
		for _, form := range l.Unread {
			fmt.Fprintln(c.err, "not read:", form)
		}
		return c.whole(l.Issues...)
	}
}

func defineClose(c *call) func(context.Context) error {
	var cl august.Closing
	c.flags.StringVar(&cl.Result, "result", "", "done, wont-do, obsolete or superseded")
	given := c.flags.String("proof", "", "commit:, log:, page: or reason: and the thing")
	c.flags.StringVar(&cl.Verdict, "verdict", "", "a review that is done: pass or changes")
	c.flags.StringVar(&cl.SupersededBy, "superseded-by", "", "the issue that takes its place")
	c.flags.StringVar(&cl.Comment, "comment", "", "a last word")
	return func(ctx context.Context) error {
		if cl.Result == "" {
			return badUse("--result is done, wont-do, obsolete or superseded")
		}
		var err error
		if *given != "" || cl.Result != "done" {
			if cl.Proof, cl.Value, err = proof("proof", *given); err != nil {
				return err
			}
		}
		ref, err := c.desk.Close(ctx, c.args[0], cl)
		return c.told(ctx, ref, err)
	}
}

func defineEdit(c *call) func(context.Context) error {
	var after, options words
	var text said
	text.define(c, "text", "another text")
	owner := c.flags.String("owner", "", "another role, by its name or the id of its form, or one single figaro: me or its 32 digits")
	about := c.flags.String("about", "", "the form, the issue or the figaro it is about")
	short := c.flags.String("short", "", "the title in a few words, at most 40 letters, for a phone")
	single := map[string]string{"title": "title", "priority": "priority", "subject": "subject", "answerer": "answerer", "not-before": "not_before"}
	for flagName := range single {
		c.flags.String(flagName, "", "another "+strings.ReplaceAll(flagName, "-", " "))
	}
	c.flags.Var(&after, "after", "the issues that must be closed first, all of them (repeat it)")
	c.flags.Var(&options, "option", "the answers to choose from, all of them (repeat it)")
	blocks := c.flags.Bool("blocks", true, "the parent's work waits for it; --blocks=false: it goes on")
	comment := c.flags.String("comment", "", "why")
	return func(ctx context.Context) error {
		e := august.Edit{Fields: map[string]any{}, Owner: *owner, Comment: *comment}
		list := func(field string, items words) {
			if strings.Join(items, "") == "" {
				e.Remove = append(e.Remove, field)
				return
			}
			all := make([]any, len(items))
			for i, item := range items {
				all[i] = item
			}
			e.Fields[field] = all
		}
		var err error
		c.flags.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "about":
				e.About = about
			case "short":
				e.Short = short
			case "after":
				list("after", after)
			case "option":
				list("options", options)
			case "blocks":
				e.Fields["blocks"] = *blocks
			case "text", "text-file":
				var said string
				said, err = text.get(c, "text")
				e.Text = &said
			case "not-before":
				if f.Value.String() == "" {
					e.Remove = append(e.Remove, "not_before")
					return
				}
				e.Fields["not_before"] = f.Value.String()
			default:
				if field, ok := single[f.Name]; ok {
					e.Fields[field] = f.Value.String()
				}
			}
		})
		if err != nil {
			return err
		}
		if len(e.Fields)+len(e.Remove) == 0 && e.Text == nil && e.Owner == "" && e.About == nil && e.Short == nil {
			return badUse("say what to change: august edit -h")
		}
		ref, err := c.desk.Edit(ctx, c.args[0], e)
		return c.told(ctx, ref, err)
	}
}

func defineValidate(c *call) func(context.Context) error {
	return func(ctx context.Context) error {
		r, err := c.desk.Validate(ctx, c.args)
		if err != nil {
			return err
		}
		if c.json {
			c.print(r)
		} else {
			for _, b := range r.Breaks {
				fmt.Fprintf(c.out, "%s  %s  %s\n", b.Rule, b.At, b.Say)
			}
			for _, n := range r.Notes {
				fmt.Fprintf(c.out, "note: %s  %s  %s\n", n.Rule, n.At, n.Say)
			}
			for _, ref := range r.Unread {
				fmt.Fprintln(c.out, "not read:", ref)
			}
		}
		if len(r.Breaks) > 0 {
			return found(len(r.Breaks))
		}
		return nil
	}
}

type found int

func (n found) Error() string { return fmt.Sprintf("%d found", int(n)) }

const (
	followEvery  = 5 * time.Second
	followSettle = time.Second
)

func (c *call) followed(mended []august.IndexReport, told []august.Delivery, err error) {
	for _, one := range mended {
		fmt.Fprintf(c.out, "%s: mended %s\n", one.Owner.Name, strings.Join(one.Differs, " "))
	}
	for _, one := range told {
		fmt.Fprintf(c.out, "%s: told how %s ended\n", one.Name, one.Issue)
	}
	if err != nil {
		fmt.Fprintln(c.err, "august index:", err)
	}
}

func defineDeliver(c *call) func(context.Context) error {
	return func(ctx context.Context) error {
		one, err := c.desk.Deliver(ctx, c.args[0])
		if err != nil {
			return err
		}
		if c.json {
			c.print(one)
			return nil
		}
		if !one.Told {
			fmt.Fprintf(c.out, "%s  %s was not told: %s\n", one.Issue, one.Name, one.Why)
			return nil
		}
		fmt.Fprintf(c.out, "%s  %s knows\n", one.Issue, one.Name)
		return nil
	}
}

func defineIndex(c *call) func(context.Context) error {
	owner := c.flags.String("owner", "", "only of this role")
	repair := c.flags.Bool("repair", false, "write what the issues say")
	first := c.flags.Bool("make", false, "make the index form and point the role form to it: only when its queue moves")
	c.flags.BoolVar(&c.endless, "follow", false, "stay, and mend every index seconds after an issue was written by whatever hand")
	person := c.flags.String("waits", "", "with --make: a list of what waits for this person")
	behind := c.flags.String("behind", "", "with --waits: the role that stands behind a question of a single figaro")
	deliver := c.flags.Bool("deliver", false, "with --follow: tell the asker of a question how it ended, when nobody has")
	return func(ctx context.Context) error {
		if *person != "" || *behind != "" {
			if !*first || *person == "" || *behind == "" || *owner != "" || c.endless {
				return badUse("a list of what waits for a person: --make --waits P --behind R")
			}
			one, err := c.desk.MakeWaits(ctx, *person, *behind)
			if err != nil {
				return err
			}
			fmt.Fprintf(c.out, "%s  %s  %d issues\n", one.Form, one.Owner.Name, one.Issues)
			return nil
		}
		if *deliver && !c.endless {
			return badUse("--deliver goes with --follow")
		}
		if c.endless {
			if *repair || *first || *owner != "" {
				return badUse("--follow stands alone: it follows every index")
			}
			return c.desk.Follow(ctx, followEvery, followSettle, *deliver, c.followed)
		}
		if *repair && *first || *first && *owner == "" {
			return badUse("--make wants --owner and no --repair")
		}
		do := august.Compare
		if *repair {
			do = august.Rebuild
		} else if *first {
			do = august.Make
		}
		all, err := c.desk.Index(ctx, *owner, do)
		if err != nil {
			return err
		}
		if c.json {
			c.print(all)
		}
		behind := 0
		for _, one := range all {
			if len(one.Differs) > 0 && !*repair {
				behind++
			}
			if !c.json {
				fmt.Fprintf(c.out, "%s  %s  %d issues, %d differ %s\n", one.Form, one.Owner.Name, one.Issues, len(one.Differs), strings.Join(one.Differs, " "))
			}
		}
		if behind > 0 {
			return found(behind)
		}
		return nil
	}
}

func defineConvert(c *call) func(context.Context) error {
	from := c.flags.String("from", "", "the form that holds the old queue")
	file := c.flags.String("table", "", "JSON, read by a person: august help convert")
	write := c.flags.Bool("write", false, "make the issues")
	return func(ctx context.Context) error {
		if *from == "" || *file == "" {
			return badUse("--from and --table are needed")
		}
		raw, err := c.read(*file, c.in)
		if err != nil {
			return err
		}
		var table august.Table
		if err := strict(raw, &table); err != nil {
			return err
		}
		var carry, there, closed, stopped int
		var names string
		err = c.desk.Convert(ctx, *from, table, *write, func(one august.Carried) {
			names = one.Table
			switch {
			case one.Problem != "":
				stopped++
			case one.There:
				there++
			case one.Skipped != "":
				closed++
			default:
				carry++
			}
			if c.json {
				if one.Would != nil {
					would := c.desk.Spec.EncodeView(*one.Would)
					one.Would = &would
				}
				c.print(one)
				return
			}
			fmt.Fprintln(c.out, one)
			for _, l := range one.Left {
				fmt.Fprintf(c.out, "    left: %s (%d bytes): %s\n", l.Field, l.Bytes, l.Why)
			}
			if one.Would != nil {
				for _, v := range append([]august.View{*one.Would}, one.Would.Children...) {
					v.Texts = one.Would.Texts
					fmt.Fprintln(c.out, "\n    "+strings.ReplaceAll(strings.TrimSpace(page(v)), "\n", "\n    "))
				}
				fmt.Fprintln(c.out)
			}
		})
		c.behind()
		if err != nil {
			return err
		}
		if !c.json {
			what := "to carry"
			if *write {
				what = "carried"
			}
			fmt.Fprintf(c.out, "%d %s, %d carried before, %d closed there, %d stopped; table %s\n", carry, what, there, closed, stopped, names)
		}
		if stopped > 0 {
			return found(stopped)
		}
		return nil
	}
}

const tableHelp = `
The table is JSON:
  roles       old name of a role: its name now, or the id of its form
  lanes       figaros that hold a claim for themselves, not for the role named with it
  people      old name of a person: his name now; a blocker that begins with "<name>:" is a question to him
  states      old state: new, claimed or closed; what is closed there is not carried
  priorities  old priority: now, next or later
  text        old fields that go into the text, in this order, after body
  comments    old fields that become comments; one that is under text too is the text only where nothing before it says any
  blockers    old fields that name what the work waits for: each becomes a child that blocks
              "*" stands for every field no other list names
  drop        old fields that stay behind; still listed as left
  entries     entry: what a person says of it. title: a better line, the old one stays in the text; asked_by: a role;
              waits: the children that block, each with title, text and for a question answerer and options, in place of those
              made from the blockers, which become a comment
  read        entry: the digest the dry run showed (--json). --write carries nothing else
Each entry is printed when it is done; with --json one object after another. Exit 3: an entry was not carried, or changed since.`
