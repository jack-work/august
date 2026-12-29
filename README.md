# August

Work orders for a fleet of agents, as typed issues on [figaro](https://github.com/jack-work/figaro) forms.

An issue is plain data on a figaro form. The command `august` is the main way to make and change one: it judges each change by a [spec](docs/spec.md) (who may change what, and when), writes it whole under the version it has read, and reads it back. Two who write at once lose nothing: one of them tries again.

It is not the only way. What writes the form itself may do so by the same spec, and `august validate` names whatever breaks it, in the form and in its history. From Go, use the [package](#from-go) beside the command.

It is young. The spec may still change without a way back.

## Install

You need a running figaro, 0.104 or later, on Linux.

```sh
nix run github:jack-work/august -- help
nix profile install github:jack-work/august
```

Or from a clone, with Go 1.25 or later: `go build ./cmd/august`.

The command finds figaro at `$XDG_RUNTIME_DIR/figaro/angelus.sock`; `AUGUST_FIGARO` names another socket. A figaro is known by `FIGARO_ARIA`, which figaro sets in its tools; without it you are a person, by your user name.

## An example

A role in figaro is a form that says who holds a job now. Issues belong to roles, so they stay when the holder changes.

```sh
figaro form new -S name='Mill Lead' -S target-aria=<figaro id>

august new --owner 'Mill Lead' --title 'The wheel stops at low water' \
  --text 'Done when it turns through a dry week.'
# prints its name, @form#id

august praxis @form#id --evidence 'log:mill/first-look.log' --in-order \
  --item 'Clean the stones | Done when the rim is bare.' \
  --item 'Mend the sieve | Done when no corn falls through.'

august list --owner 'Mill Lead'
august claim @form#id
august close @form#id --result done --proof 'log:mill/stones.log'
```

`august help` lists the commands, `august help <command>` has flags and an example, and each takes `--json`.

## From Go

`github.com/jack-work/august/sdk` does what the command does, by the same spec and the same write path. Its surface is small and kept stable; the packages beside it may change.

```go
c, err := sdk.Open(sdk.Options{})
if err != nil {
	return err
}
ref, err := c.New(ctx, sdk.Order{
	Owner: "Mill Lead",
	Title: "The wheel stops at low water",
	Text:  "Done when it turns through a dry week.",
})
if err != nil {
	return err
}
if _, err := c.Claim(ctx, ref, 0); err != nil {
	return err
}
_, err = c.Close(ctx, ref, sdk.Closing{Result: "done", Proof: "log", Value: "mill/stones.log"})
```

- `Options` may stay empty: figaro is then found as the command finds it, and `FIGARO_ARIA` says who acts. `Socket`, `Person` and `As` say it otherwise.
- `New`, `Praxis`, `Claim`, `GiveUp`, `Comment`, `Edit`, `Close`, `Reopen`, `Show`, `List` and `Validate` are the commands of that name. An `Order` with a `Parent` makes a child. A term of 0 claims for as long as the spec allows; a term counts in whole hours.
- A `*Refused` error lists what the spec does not allow. `ErrMoved` means that others were faster each time: try again.
- `Behind` gives what was written while an index could not follow.
- A `Client` serves one goroutine at a time.

## In the code

| part | what it does |
|---|---|
| [spec.json](spec.json) | fields, states, rights and limits as data; the command and the validator read it |
| [proto/august/v1](proto/august/v1/issue.proto), `wire.go` | the stored shape as protobuf, and the way between it and the names of the command |
| `spec.go`, `check.go`, `change.go` | read the spec, judge a set of forms, judge one change |
| `desk.go`, `acts.go`, `view.go` | read forms, act on an issue, write it back under its version, list |
| `index.go` | keep the index form of a role level with its issues |
| `convert.go` | carry the entries of an older queue over |
| `internal/figaro`, `internal/fake` | the forms of a running figaro, and the same in memory |
| `sdk` | the same for Go programs |
| `cmd/august` | the command |

`go test ./...` needs no figaro. The scripts in `testdata/scripts.json` run on the fake, and on a throwaway figaro when `AUGUST_LIVE_FIGARO` names its binary; that test refuses to start where `/run/user` exists.

## Licence

See [LICENSE](LICENSE).
