# August: the spec of a work order

Made from `spec.json` by `go test -run Page -update`; a test fails when the two differ. The tables are the file, the examples are the test fixtures as they are stored. All names in them are made up.

One issue is one figaro form, under the single key `august`. One key, because figaro checks a version for one key at a time: so each write is whole, or refused because someone else wrote first.

The shape stands in [proto/august/v1/issue.proto](../proto/august/v1/issue.proto), and an issue is stored as protobuf's own JSON: an enum by its name (`NEW`, `WONT_DO`), a long text in a field of its own (`text_blob`), a child as `{"item": ...}` or `{"form": "@..."}`. The command shows and takes the same names in small letters, as the tables below have them. Who may change what, and the limits, stand in `spec.json`. A field that neither knows is refused.

- **Names.** An issue is written `@form#id`. An inline item lives in its parent's `children` under its id. Moved out, it keeps the id, and the old place points to the new form, so an old name still leads to it.
- **A copy.** A stop in the middle of moving an item out can leave a copy of it. The parent decides which of the two is the issue: nothing is written to the other, a list marks it, and `august repair` links or retires it.
- **Order.** Children run side by side; `after` names what must be closed first. Every open child keeps its parent from closing. `blocks` says more: the parent's work itself cannot go on.
- **Worked out, never stored.** Blocked: a child with `blocks` is open. Waiting: something in `after` is open. A blocking child counts as at least as urgent as its parent. A claim that ran out counts as new.
- **Praxis** breaks an issue up into children on evidence: a commit, a log, a page or a sentence. The evidence stays with the issue, and it is made again whenever new evidence shows that more is needed, also when the issue has children or is claimed. One plain item or one review needs none; two at once do.
- **Another try is another child.** Each attempt is a child with its own claim, log and result. A failed one is closed as superseded by the next, with its log as the proof.
- **Review** is a state for one reading. The holder gives what is to be read, his claim stands still, and anybody but him reads it: who closes it passes it and names him as who did the work, who sends it back says why, and he goes on under a new term. No successor in the role he claimed for may read it either. Two readings side by side, or a reading with a claim of its own, are child issues of type review.
- **Long texts** live on a form of their own, written once, named with length and sha256. Not in a file beside it: the text then stands wherever its issue stands, under the same rights, and needs no commit.
- **Who a party is.** Seats change hands. A role is written with its name and the id of its form; the id decides, for figaro lets two roles bear one name. One who is written down with a role stands for the role: whoever holds it now may do what he could, and he himself no longer. One without a role stands for that figaro alone; what such a figaro asked, the owner may change in its place.
- **A role that is gone** answers for nothing. The validator names its open issues, and who asked for one, or a person, gives it to another role, with a comment that says why. A role with a new name keeps its issues.
- **Who acted** is what the CLI wrote: a record and no proof. A figaro can write past the CLI, and a tool can call itself a person. The form's history names the figaro behind each write.
- **A question** is for a person, and its owner is the role that asks. The answer is his words, with the place where he said them; whoever writes it down closes the question.
- **The index** of a role is a copy for lists, trees and watchers, one entry for each issue. Read it with `august list`, `august index` or by its form; do not study it, for a study shows a figaro only the first bytes of a large value.
- **An old entry** is carried over once: `carried` names its form, its key and the sha256 of what was read. Its claim keeps its own end. What found no place is printed, and a second run names an entry that has changed there since. One person carries a queue over, one run at a time.
- **Checked or not.** The validator names each break by the rule in the last table. What it could not read (a form it was not given) it lists as unread, never as good.
