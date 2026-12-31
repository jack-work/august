---
name: august
description: Work orders as August issues on figaro forms, with the `august` command. Read before posting, claiming, changing, answering or closing any work order, before asking a person a question that somebody waits for, and before breaking work up into parts. The command is the way to write; never edit an issue form by hand.
---

# august

A work order is an issue: one figaro form, owned by a ROLE. `august help <command>` has every flag and an example; `august spec` has the rules. The command refuses what the spec does not allow and says which rule.

An issue is named `@form#id`, or `@form` for the issue the form holds. Quote it in a shell: `#` begins a comment there.

## Every day

```sh
august list --owner 'Mill Lead'          what is open, the most urgent first
august list --mine                       what you hold
august list --answerer miller            what waits for that person
august show '@form#id'                   the whole issue: text, children, comments
august claim '@form#id'                  take it; again to keep it for another term
august comment '@form#id' --text '...'   say what is new
august close '@form#id' --result done --proof commit:<sha>
august give-up '@form#id' --comment 'why'
```

A claim ends by itself after 24 hours. Claim before you work, claim again while you go on, give up what you leave.

## Post work

```sh
august new --owner 'Mill Lead' --title 'The wheel stops at low water' \
  --text 'What is wrong. Done when it turns through a dry week.' --for miller
```

- The title is one line that a person understands without the text. The text says when it is done.
- `--for` names the person whose wish it is. `--priority now|next|later`; only the asker changes it later.
- A long text goes in with `--text-file`. Never a key or a password: name where it lives.

## Something stands in the way

Do not write "blocked" into a text. Make it a child, and the issue shows as blocked until the child is closed:

```sh
august child '@form#id' --title 'The stones are clean' --text 'Done when the rim is bare.'
```

- `--beside` when the work goes on meanwhile. `--owner` when another role does it.
- An issue that waits for one that exists already: `august edit '@form#id' --after '@other#id'`. It names all of them, not one more.
- It hangs under the wrong issue: `august move '@form#id' --under '@other#id'`, by its asker or owner, who must also be the asker, owner or holder of the new parent. Use the name it prints. Moving a child away that blocks sets the old parent free, and it says so.
- A day it must not start before: `--not-before 2026-01-06T08:00:00Z`.
- Several parts at once is a praxis, and it names what was found: `august praxis '@form#id' --evidence log:mill/first-look.log --in-order --item 'title | text' --item 'title | text'`.

## Ask a person

```sh
august child '@form#id' --type question --answerer miller --title 'Sell the old stone or keep it?' \
  --option sell --option keep --text 'What he has to know to answer.'
august answer '@question#id' --words 'Keep it, we may need it.' --where 'Telegram, 5 January 09:10' --option keep
```

- The title is the question itself, in words he understands without a log.
- One thing asked of him is ONE question. Look at `august list --answerer <him>` first; let other issues wait for it with `--after`.
- A figaro without a role asks as itself: `--owner me` is the default then, and the answer comes to it.
- KEEP THE TITLE SHORT, under 60 letters; it rings on a phone, which shows about 40. The rest belongs in the text, which goes along whole. If the question can not be put so shortly, give both: `--short 'Sell the old stone?'`, at most 40 letters.
- `--about '@form'`, `'@form#id'` or a figaro's 32 digits: what the question is about, so that a page shows it there too.
- Whoever hears the answer, in a comment or a chat too, writes it down at once, in his words: that is the owner's duty. It closes the question and frees what waited.
- The owner is told once when a question ends. Nobody else has to tell him.

## Reviews

The work is done and somebody should read it: give it to be read, with what there is to read.

```sh
august review '@form#id' --proof 'commit:<repo> <sha>' --comment 'what the reader has to know'
august list --state review                                  what waits for a reader
august close '@form#id' --result done                       it passes; what was given is the proof
august send-back '@form#id' --why 'what is not right yet'   its holder has it again
```

- Anybody may read it but its holder, and nobody who holds the role he claimed for. The claim stands still meanwhile. After a new commit give it again with `august review`.
- Say all findings in one comment, or in a page the comment names, and send it back once.
- Two readings side by side are children: `august child '@form#id' --type review --owner 'Mill Reader' --title '...' --text '...' --subject '<repo> <sha>'`. Each reader claims his and closes it with `--verdict pass` or `--verdict changes`. While the newest verdict is changes, the work can not be closed as done.

## Close

- `done` wants a commit, log or page as `--proof`. `wont-do`, `obsolete` and `superseded` also take a sentence: `--proof 'reason:...'`. `superseded` names the other issue with `--superseded-by`.
- All children are closed first. Nothing is ever deleted; `august reopen --why` opens it again.
- A try that failed is closed as superseded by the next try, with its log as the proof.

## When it refuses

| exit | what to do |
|---|---|
| 2 | used wrongly: `august help <command>` |
| 3 | the spec does not allow it, and says why. `wrong_party`: only the asker, the owner or the holder may do this. Ask one of them, or leave a comment; never write past the command |
| 4 | others kept writing the same issue: try again |
| 5 | there is no such issue |
| 6 | done, but an issue it shows breaks the spec: each break is named with its issue and field. Somebody wrote the form by hand. Tell its owner; do not mend it past the command yourself |

`note: ... the index ... is behind`: your change IS written; run the `--repair` line it prints. With several roles say which one acts: `--as 'Mill Lead'`.
