# August: the spec of a work order

Made from `spec.json` by `go test -run Page -update`; a test fails when the two differ. The tables are the file, the examples are the test fixtures as they are stored. All names in them are made up.

One issue is one figaro form, under the single key `august`. One key, because figaro checks a version for one key at a time: so each write is whole, or refused because someone else wrote first.

The shape stands in [proto/august/v1/issue.proto](../proto/august/v1/issue.proto), and an issue is stored as protobuf's own JSON: an enum by its name (`NEW`, `WONT_DO`), a long text in a field of its own (`text_blob`), a child as `{"item": ...}` or `{"form": "@..."}`. The command shows and takes the same names in small letters, as the tables below have them. Who may change what, and the limits, stand in `spec.json`. A field that neither knows is refused.

- **Names.** An issue is written `@form#id`. An inline item lives in its parent's `children` under its id. Moved out, it keeps the id, and the old place points to the new form, so an old name still leads to it.
- **Another parent.** `august move` hangs an issue under another one. Its asker or owner does it, if he may add a child to the new parent too; a ring is refused, and so is a closed parent. An inline item gets a form of its own first. The old parent keeps a signpost, `{"form": "@...", "moved": true}`: old names go on leading to the issue, and it counts as a child no more. Three forms are written one after the other, the new parent first, so at every moment it hangs somewhere; after a stop the same command finishes it.
- **A copy.** A stop in the middle of moving an item out can leave a copy of it. The parent decides which of the two is the issue: nothing is written to the other, a list marks it, and `august repair` links or retires it.
- **Order.** Children run side by side; `after` names what must be closed first. Every open child keeps its parent from closing. `blocks` says more: the parent's work itself cannot go on.
- **Worked out, never stored.** Blocked: a child with `blocks` is open. Waiting: something in `after` is open. A blocking child counts as at least as urgent as its parent. A claim that ran out counts as new.
- **Praxis** breaks an issue up into children on evidence: a commit, a log, a page or a sentence. The evidence stays with the issue, and it is made again whenever new evidence shows that more is needed, also when the issue has children or is claimed. One plain item or one review needs none; two at once do.
- **Another try is another child.** Each attempt is a child with its own claim, log and result. A failed one is closed as superseded by the next, with its log as the proof.
- **Review** is a state for one reading. The holder gives what is to be read, his claim stands still, and anybody but him reads it: who closes it passes it and names him as who did the work, who sends it back says why, and he goes on under a new term. No successor in the role he claimed for may read it either. Two readings side by side, or a reading with a claim of its own, are child issues of type review.
- **Long texts** live on a form of their own, written once, named with length and sha256. Not in a file beside it: the text then stands wherever its issue stands, under the same rights, and needs no commit.
- **Who a party is.** Seats change hands. A role is written with its name and the id of its form; the id decides, for figaro lets two roles bear one name. One who is written down with a role stands for the role: whoever holds it now may do what he could, and he himself no longer. One without a role stands for that figaro alone; what such a figaro asked, the owner may change in its place.
- **A role that is gone** answers for nothing. The validator names its open issues, and who asked for one, or a person, gives it to another role, with a comment that says why. A role with a new name keeps its issues.
- **Who acted** is what the CLI wrote: a record and no proof. A figaro can write past the CLI, and a tool can call itself a person. The form's history names the figaro behind each write. What a person wrote by hand is judged by what the form says now, not by the way it came there; what a person erased is a note, no break.
- **A question** is for a person, and its owner is the role that asks. The answer is his words, with the place where he said them; whoever writes it down closes the question.
- **Beside an issue** stand fields that an older August does not know, under `august_more` by the id of the issue: what it is `about` (any form, issue or figaro), its title in `short` for a phone, a single figaro as its `owner`, and the mark that its answer was `delivered`. An older one reads and writes the issue and leaves them alone.
- **A single figaro** may own an issue without a role: `--owner me`, and by itself for one that holds none. The answer goes to him. A role stands behind him in `owner`, for a figaro can go and the issue stays.
- **What waits for a person** stands in one form named `august waits <person>`: his open questions and nothing else, for a page to show. `august index` compares and mends it like an index, and the issue is right where they differ.
- **An answer is told once.** `august deliver` tells whoever holds the role now, or the single figaro, and writes the mark. If nobody is there it sends nothing and waits. `august index --follow --deliver` does it for each question that closed since the list was made and bears no mark after a minute, however it was closed. Who wrote the answer down himself is not told of it.
- **The index** of a role is a copy for lists, trees and watchers, one entry for each issue. Read it with `august list`, `august index` or by its form; do not study it, for a study shows a figaro only the first bytes of a large value.
- **An old entry** is carried over once: `carried` names its form, its key and the sha256 of what was read. Its claim keeps its own end. What found no place is printed, and a second run names an entry that has changed there since. One person carries a queue over, one run at a time.
- **By hand.** A person may write straight on the form. The index follows: `august index --follow` stays, sees within seconds which issues were written by whatever hand, and mends their entries. It reads issues and writes only indexes.
- **Broken by hand.** An issue that breaks the spec stops no other. Whatever shows it names the issue, the field and what is wrong, on standard error and under `broken` in the JSON, and ends with exit 6. Its entry in the index keeps what stood there before, with `broken` beside it, until the form is right again; its comments are counted all the same.
- **Checked or not.** The validator names each break by the rule in the last table. What it could not read (a form it was not given) it lists as unread, never as good.

## The fields of an issue

| field | what | there | changed by |
|---|---|---|---|
| `spec` | version of this file | always with place root or child | never |
| `id` | 12 random hex digits, given once | always | never |
| `type` | kind of work: work, review, question | always | never |
| `title` | one line for people | always | asker, owner; while new |
| `text` | what is asked and when it is done | always | asker, owner; while new |
| `owner` | the role that answers for it | always | only by: hand over, take in |
| `asked` | who made it, and when | always | never |
| `answerer` | the person who has to answer, by name | always with type question | asker, owner; while new or claimed |
| `options` | the answers to choose from | may be, with type question | asker; while new |
| `priority` | how urgent: now, next, later | always | asker; while new or claimed or review |
| `state` | where it stands: new, claimed, review, closed | always | only by: claim, give up, review, pass, send back, take back, close, answer, take out, reopen |
| `claim` | who works on it, and until when | always with state claimed or review | only by: claim, renew, give up, pass, send back, take back, close, answer, take out |
| `offered` | what the holder gives to be read; it proves the work when it passes | always with state review | only by: give up, review, pass, send back, take back, take out |
| `close` | result, proof and who closed it | always with state closed | only by: pass, close, answer, take out, reopen |
| `subject` | what is to be read: a commit, a span, a page | always with type review | asker; while new |
| `verdict` | what the reviewer found: pass, changes | always with result done, state closed, type review | only by: close, reopen |
| `parent` | the issue it is a child of; an inline item needs none | may be, with place root or child | only by: move |
| `blocks` | true: the parent's work cannot go on before it is closed | always with place child or inline | asker, owner, parent_holder; while new or claimed or review |
| `after` | issues that must be closed before it is claimed; none: side by side | may be | asker, owner, holder, parent_holder; while new or claimed |
| `not_before` | it is not claimed before this time | may be | asker, owner; while new or claimed |
| `carried` | the old entry it was made from; only then may another stand as the asker | may be | never |
| `children` | by id: an item written out here, or a pointer to its own form | may be, with place root or child | only by: child, praxis, move out |
| `praxis` | by id: on what evidence it was broken up, and into what | may be, with place root or child | only by: praxis |
| `comments` | by id: who said what, and when | may be | only by: comment |

## Types

| type | means | done is proved by |
|---|---|---|
| work | something to be made, changed, found out or decided | commit, log, page |
| review | a reading of its parent's work by another than its holder | commit, log, page |
| question | something a person has to say; the answer closes it | answer |

## States

| state | means |
|---|---|
| new | nobody works on it; a claim that has run out counts as new |
| claimed | one holder works on it until the claim runs out |
| review | the holder is done and waits for a reader; his claim stands still and does not run out |
| closed | it has a result and a proof |

## Actions

| action | from | to | by | means |
|---|---|---|---|---|
| claim | new | claimed | anyone | take it; refused before not_before and while something in after is open |
| renew | claimed | claimed | holder | keep it for another term |
| give up | claimed, review | new | holder, owner | hand it back |
| review | claimed, review | review | holder | the work is done: give it to be read; again when there is something newer to read; only a work |
| pass | review | closed | reviewer | read and right; it names who did the work (done); only a work |
| send back | review | claimed | reviewer | to the same holder for a new term, only with a comment that says why |
| take back | review | claimed | holder | go on with it before anybody has read it |
| close | claimed | closed | holder | end it with a result and a proof (done, wont-do, obsolete, superseded) |
| answer | new, claimed | closed | anyone | write down what the person said (done); only a question |
| take out | new, claimed, review | closed | asker, owner, parent_holder | end it undone, with the reason (wont-do, obsolete, superseded) |
| reopen | closed | new | asker, owner | only with a comment that says why |
| hand over | new | same | owner | give it to another role |
| take in | new, claimed, review | same | asker | only when the owner's role is gone: name another, with a comment that says why |
| comment | new, claimed, review, closed | same | anyone | add one; none is changed or removed |
| child | new, claimed, review | same | asker, owner, holder | add one plain item or one review |
| praxis | new, claimed, review | same | asker, owner, holder | break it up into children on the evidence it names; again when new evidence comes |
| move | new, claimed, review | same | asker, owner | hang it under another issue, where the same one may add a child; the old parent keeps a signpost, so old names still lead to it |
| move out | new, claimed, review, closed | same | anyone | an inline item gets a form of its own, word for word, and keeps its id; an action that makes it too big for its parent does so first |

## Who

| party | is |
|---|---|
| asker | who made the issue (asked.by); for a figaro without a role, and for a role that is gone, the owner stands in |
| owner | who holds the role named in owner, and the single figaro named beside it |
| holder | who has the running claim (claim.by) |
| parent_holder | the holder of the parent |
| reviewer | anyone but the holder: not that figaro, and nobody who holds the role it claimed for |
| anyone | every figaro and every person |

## Results

| result | means | proof |
|---|---|---|
| done | what was asked exists | commit, log, page |
| wont-do | it could be done and will not be | commit, log, page, reason |
| obsolete | it no longer applies; also how an item is taken out | commit, log, page, reason |
| superseded | another issue takes its place, named in superseded_by | commit, log, page, reason |

## Limits

| limit | value |
|---|---|
| a title and every other single line, bytes | 120 |
| the title in short, letters | 40 |
| a title above this is warned of, letters | 60 |
| a text before it becomes a blob, bytes | 1024 |
| one inline item, bytes | 2048 |
| all inline items of a parent, bytes | 16384 |
| one issue with all it carries, bytes | 65536 |
| one blob, bytes | 98304 |
| a claim, hours | 24 |
| a claim carried over from an old entry, hours | 168 |
| a closed issue in the index, days | 7 |

## The smaller shapes

| shape | field | what | there |
|---|---|---|---|
| role | `form` | the role's form: this decides which role is meant | always |
| role | `name` | its name when it was written, for people | always |
| actor | `role` | the role acted for | may be |
| actor | `figaro` | the figaro that acted | may be |
| actor | `person` | a person at a terminal; counts as every party | may be |
| asked | `by` | the asker | always |
| asked | `at` | for 'the oldest first' | always |
| asked | `for` | the person whose wish it is, by name | may be |
| claim | `by` | the holder | always |
| claim | `until` | when it runs out | always |
| close | `by` | who closed it, and for an answer who wrote it down | always |
| close | `result` | how it ended: done, wont-do, obsolete, superseded | always |
| close | `proof` | what shows it | always |
| close | `superseded_by` | the issue that takes its place | always with result superseded |
| close | `work_by` | who did the work, when its reader closed it | may be |
| proof | `kind` | what sort: commit, log, page, reason, answer | always |
| proof | `value` | the commit, path, address, sentence or words | always |
| proof | `where` | where and when he said it | always with proof answer |
| proof | `option` | the option he chose | may be, with proof answer |
| praxis | `by` | who broke it up | always |
| praxis | `at` | when | always |
| praxis | `evidence` | what was found | always |
| praxis | `made` | the children it made | always |
| comment | `by` | its author | always |
| comment | `at` | when it was said | always |
| comment | `text` | what was said | always |
| pointer | `form` | the form the item lives on | always |
| pointer | `moved` | true: a signpost; it hangs under another issue now and is no child here | may be |
| blob_ref | `blob` | the form that holds the text | always |
| blob_ref | `sha256` | of the text | always |
| blob_ref | `bytes` | length of the text | always |
| blob | `spec` | version of this file | always |
| blob | `text` | the text, written once | always |
| carried | `by` | who carried it over | always |
| carried | `from` | form and key of the old entry | always |
| carried | `sha256` | of the old entry as it was read | always |
| index | `spec` | version of this file | always |
| index | `owner` | the role whose open issues these are | always |
| index | `issues` | by id; a copy, the issue is the truth | may be |
| entry | `form` | where the issue stands | always |
| entry | `parent` | the issue it is a child of | may be |
| entry | `children` | all its children, closed ones and those of other owners too | may be |
| entry | `title` | as in the issue | always |
| entry | `type` | as in the issue: work, review, question | always |
| entry | `state` | as in the issue; a claim that ran out still says claimed: new, claimed, review, closed | always |
| entry | `holder` | claim.by | may be |
| entry | `until` | claim.until | may be |
| entry | `offered` | as in the issue | may be |
| entry | `priority` | as in the issue: now, next, later | always |
| entry | `blocks` | as in the issue | may be |
| entry | `after` | as in the issue | may be |
| entry | `not_before` | as in the issue | may be |
| entry | `answerer` | as in the issue | may be |
| entry | `result` | close.result: done, wont-do, obsolete, superseded | may be |
| entry | `verdict` | as in the issue: pass, changes | may be |
| entry | `asked_at` | asked.at | always |
| entry | `closed_at` | when it was closed; it leaves the index some days later | may be |
| entry | `comments` | how many it has, so that a new one is seen | may be |
| entry | `broken` | the issue breaks the spec, by rule and field; the entry says what stood there before it broke | may be |

## What the validator names

| break | seen in | means |
|---|---|---|
| `not_an_issue` | a form | the form holds neither an issue nor a blob |
| `unknown_field` | a form | a field this file does not name |
| `missing_field` | a form | a field that must be there is not |
| `misplaced_field` | a form | a field that does not belong to this state, type, place or result |
| `wrong_kind` | a form | a value of the wrong kind |
| `too_long` | a form | a title, text, item or issue over its limit |
| `bad_proof` | a form | a proof the result or the type does not accept, or an option nobody offered |
| `wrong_key` | a form | an inline item stands under another id than its own, or a form bears another name than its issue |
| `duplicate_id` | a form | two issues carry one id |
| `carried_twice` | a form | two issues are made from one old entry |
| `two_in_one` | a form | a form holds more than one of an issue, a long text and an index |
| `dangling` | a form | a reference to an issue or text that is not there |
| `blob_changed` | a form | a blob does not match its length or sha256 |
| `lost_link` | a form | parent and child do not name each other |
| `open_child` | a form | a closed issue has an open child |
| `review_not_passed` | a form | closed as done while its newest finished review asks for changes |
| `own_review` | a form | a review by the one whose work it reads |
| `no_owner` | a form | the owner of an open issue is a form that is no role, or no role any more: nobody answers for it |
| `renamed` | a note | no break: the owner's role bears another name now |
| `index_behind` | a note | no break: an index form does not say what the issues say |
| `second_index` | a note | no break: an index form its role does not point to |
| `loose_text` | a note | no break: a long text no issue names |
| `cycle` | a form | issues that wait for each other in a ring |
| `fixed_field` | a change | a field that never changes, or not in this state, was changed |
| `wrong_party` | a change | the one who acted may not do this |
| `no_such_step` | a change | no action leads from the old state to the new one |
| `wrong_name` | a change | asked, claim, close, carried, a praxis or a comment names another than the one who acted |
| `no_evidence` | a change | broken up without a praxis, or a praxis that does not name the children it made |
| `erased` | a change | an issue, item or comment was removed, or a comment or a praxis was changed |
| `claim_term` | a change | a claim that ends in the past or runs longer than claim_hours |
| `must_wait` | a change | claimed before not_before or while something in after is open |
| `without_why` | a change | reopened, or taken in from a role that is gone, without a comment by the same one |

## One issue, whole

Form `@00000000000000000000000000000a01`:

```json
{
  "august": {
    "after": [
      "@00000000000000000000000000000d01#0000000000d1"
    ],
    "asked": {
      "at": "2026-01-05T08:00:00Z",
      "by": {
        "person": "miller"
      }
    },
    "claim": {
      "by": {
        "figaro": "cccccccccccccccccccccccccccccccc"
      },
      "until": "2026-01-06T12:00:00Z"
    },
    "comments": {
      "0000000000a9": {
        "at": "2026-01-05T10:30:00Z",
        "by": {
          "figaro": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
          "role": {
            "form": "@00000000000000000000000000000f01",
            "name": "Mill Lead"
          }
        },
        "text": "Seen twice this week, both times before noon."
      }
    },
    "id": "0000000000a1",
    "owner": {
      "form": "@00000000000000000000000000000f01",
      "name": "Mill Lead"
    },
    "priority": "NEXT",
    "spec": 1,
    "state": "CLAIMED",
    "text_blob": {
      "blob": "@00000000000000000000000000000c01",
      "bytes": 1400,
      "sha256": "3cda3adcc6911597c50e8272ec8b91ef1cc6c193f66a220219036a51557469ba"
    },
    "title": "The mill wheel stops at low water",
    "type": "WORK"
  }
}
```

Form `@00000000000000000000000000000c01`:

```json
{
  "august_blob": {
    "spec": 1,
    "text": "The mill wheel stops at low water.\nThe mill wheel stops at low water.\nThe mill wheel stops at low water.\nThe mill wheel stops at low water.\nThe mill wheel stops at low water.\nThe mill wheel stops at low water.\nThe mill wheel stops at low water.\nThe mill wheel stops at low water.\nThe mill wheel stops at low water.\nThe mill wheel stops at low water.\nThe mill wheel stops at low water.\nThe mill wheel stops at low water.\nThe mill wheel stops at low water.\nThe mill wheel stops at low water.\nThe mill wheel stops at low water.\nThe mill wheel stops at low water.\nThe mill wheel stops at low water.\nThe mill wheel stops at low water.\nThe mill wheel stops at low water.\nThe mill wheel stops at low water.\nThe mill wheel stops at low water.\nThe mill wheel stops at low water.\nThe mill wheel stops at low water.\nThe mill wheel stops at low water.\nThe mill wheel stops at low water.\nThe mill wheel stops at low water.\nThe mill wheel stops at low water.\nThe mill wheel stops at low water.\nThe mill wheel stops at low water.\nThe mill wheel stops at low water.\nThe mill wheel stops at low water.\nThe mill wheel stops at low water.\nThe mill wheel stops at low water.\nThe mill wheel stops at low water.\nThe mill wheel stops at low water.\nThe mill wheel stops at low water.\nThe mill wheel stops at low water.\nThe mill wheel stops at low water.\nThe mill wheel stops at low water.\nThe mill wheel stops at low water.\n"
  }
}
```

## One with children, a review and comments

Form `@00000000000000000000000000000b01`:

```json
{
  "august": {
    "asked": {
      "at": "2026-01-05T08:00:00Z",
      "by": {
        "figaro": "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
        "role": {
          "form": "@00000000000000000000000000000f02",
          "name": "Mill Reader"
        }
      }
    },
    "children": {
      "0000000000b2": {
        "item": {
          "asked": {
            "at": "2026-01-05T09:00:00Z",
            "by": {
              "figaro": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
              "role": {
                "form": "@00000000000000000000000000000f01",
                "name": "Mill Lead"
              }
            }
          },
          "blocks": true,
          "close": {
            "by": {
              "figaro": "cccccccccccccccccccccccccccccccc"
            },
            "proof": {
              "kind": "LOG",
              "value": "mill/stones.log"
            },
            "result": "DONE"
          },
          "id": "0000000000b2",
          "owner": {
            "form": "@00000000000000000000000000000f01",
            "name": "Mill Lead"
          },
          "priority": "NEXT",
          "state": "CLOSED",
          "text": "Done when the log shows it.",
          "title": "Clean the stones",
          "type": "WORK"
        }
      },
      "0000000000b3": {
        "item": {
          "after": [
            "@00000000000000000000000000000b01#0000000000b2"
          ],
          "asked": {
            "at": "2026-01-05T09:00:00Z",
            "by": {
              "figaro": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
              "role": {
                "form": "@00000000000000000000000000000f01",
                "name": "Mill Lead"
              }
            }
          },
          "blocks": true,
          "id": "0000000000b3",
          "owner": {
            "form": "@00000000000000000000000000000f01",
            "name": "Mill Lead"
          },
          "priority": "NEXT",
          "state": "NEW",
          "text": "Done when the log shows it.",
          "title": "Mend the sieve",
          "type": "WORK"
        }
      },
      "0000000000b4": {
        "form": "@00000000000000000000000000000b04"
      },
      "0000000000b5": {
        "item": {
          "asked": {
            "at": "2026-01-05T10:00:00Z",
            "by": {
              "figaro": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
              "role": {
                "form": "@00000000000000000000000000000f01",
                "name": "Mill Lead"
              }
            }
          },
          "blocks": true,
          "close": {
            "by": {
              "figaro": "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
              "role": {
                "form": "@00000000000000000000000000000f02",
                "name": "Mill Reader"
              }
            },
            "proof": {
              "kind": "LOG",
              "value": "mill/reading-1.log"
            },
            "result": "DONE"
          },
          "comments": {
            "0000000000b9": {
              "at": "2026-01-05T11:00:00Z",
              "by": {
                "figaro": "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
                "role": {
                  "form": "@00000000000000000000000000000f02",
                  "name": "Mill Reader"
                }
              },
              "text": "The lower stone still has grit at the rim."
            }
          },
          "id": "0000000000b5",
          "owner": {
            "form": "@00000000000000000000000000000f02",
            "name": "Mill Reader"
          },
          "priority": "NEXT",
          "state": "CLOSED",
          "subject": "mill/stones.log",
          "text": "Done when the log shows it.",
          "title": "Read the cleaning of the stones",
          "type": "REVIEW",
          "verdict": "CHANGES"
        }
      }
    },
    "claim": {
      "by": {
        "figaro": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
        "role": {
          "form": "@00000000000000000000000000000f01",
          "name": "Mill Lead"
        }
      },
      "until": "2026-01-06T12:00:00Z"
    },
    "comments": {
      "0000000000b8": {
        "at": "2026-01-05T11:10:00Z",
        "by": {
          "figaro": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
          "role": {
            "form": "@00000000000000000000000000000f01",
            "name": "Mill Lead"
          }
        },
        "text": "Clean the rim again, then a second reading."
      }
    },
    "id": "0000000000b1",
    "owner": {
      "form": "@00000000000000000000000000000f01",
      "name": "Mill Lead"
    },
    "praxis": {
      "0000000000b7": {
        "at": "2026-01-05T09:00:00Z",
        "by": {
          "figaro": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
          "role": {
            "form": "@00000000000000000000000000000f01",
            "name": "Mill Lead"
          }
        },
        "evidence": {
          "kind": "LOG",
          "value": "mill/first-look.log"
        },
        "made": [
          "0000000000b2",
          "0000000000b3",
          "0000000000b4"
        ]
      }
    },
    "priority": "NOW",
    "spec": 1,
    "state": "CLAIMED",
    "text": "Ten sacks. Done when the store has them.",
    "title": "Grind the winter wheat",
    "type": "WORK"
  }
}
```

Form `@00000000000000000000000000000b04`:

```json
{
  "august": {
    "asked": {
      "at": "2026-01-05T09:00:00Z",
      "by": {
        "figaro": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
        "role": {
          "form": "@00000000000000000000000000000f01",
          "name": "Mill Lead"
        }
      }
    },
    "blocks": false,
    "id": "0000000000b4",
    "owner": {
      "form": "@00000000000000000000000000000f01",
      "name": "Mill Lead"
    },
    "parent": "@00000000000000000000000000000b01#0000000000b1",
    "priority": "NEXT",
    "spec": 1,
    "state": "NEW",
    "text": "Done when the log shows it.",
    "title": "Bring the sacks",
    "type": "WORK"
  }
}
```

## A question to a person, answered

Form `@00000000000000000000000000000a02`:

```json
{
  "august": {
    "answerer": "miller",
    "asked": {
      "at": "2026-01-05T08:00:00Z",
      "by": {
        "figaro": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
        "role": {
          "form": "@00000000000000000000000000000f01",
          "name": "Mill Lead"
        }
      },
      "for": "miller"
    },
    "close": {
      "by": {
        "figaro": "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
        "role": {
          "form": "@00000000000000000000000000000f02",
          "name": "Mill Reader"
        }
      },
      "proof": {
        "kind": "ANSWER",
        "option": "keep",
        "value": "Keep it, we may need it.",
        "where": "Telegram, 5 January 09:10"
      },
      "result": "DONE"
    },
    "id": "0000000000a2",
    "options": [
      "sell",
      "keep"
    ],
    "owner": {
      "form": "@00000000000000000000000000000f01",
      "name": "Mill Lead"
    },
    "priority": "NOW",
    "spec": 1,
    "state": "CLOSED",
    "text": "The buyer waits until Friday.",
    "title": "Sell the old stone or keep it?",
    "type": "QUESTION"
  }
}
```
