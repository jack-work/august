# August

Work orders as typed issues on figaro forms. `august` is the one way to make or change one.

- [docs/spec.md](docs/spec.md): what an issue is, who may change what and when, with examples
- [spec.json](spec.json): the same as data; the command and the validator read it
- `august help`: the commands

| part | what it does |
|---|---|
| `spec.go`, `check.go`, `change.go` | read the spec, judge a set of forms, judge one change |
| `desk.go`, `acts.go`, `view.go` | read forms, act on an issue, write it back under its version, list |
| `index.go` | keep the index form of a role level with its issues |
| `convert.go` | carry the entries of an old queue over |
| `internal/figaro` | the forms of a running figaro |
| `internal/fake` | the same in memory, with figaro's own patches |
| `cmd/august` | the command |

`testdata/scripts.json` runs on the fake, and on a real, throwaway figaro when `AUGUST_LIVE_FIGARO` names its binary.
