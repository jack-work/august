package august

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"slices"
)

//go:embed spec.json
var specJSON []byte

type Spec struct {
	Version    int                `json:"spec"`
	FormKey    string             `json:"form_key"`
	BlobKey    string             `json:"blob_key"`
	IndexKey   string             `json:"index_key"`
	BesideKey  string             `json:"beside_key"`
	WaitsKey   string             `json:"waits_key"`
	PointerKey string             `json:"pointer_key"`
	Limits     Limits             `json:"limits"`
	Types      []Type             `json:"types"`
	States     []Named            `json:"states"`
	Results    []Result           `json:"results"`
	Proofs     []Named            `json:"proofs"`
	Priorities []Named            `json:"priorities"`
	Verdicts   []Named            `json:"verdicts"`
	Parties    []Named            `json:"parties"`
	Shapes     map[string][]Field `json:"shapes"`
	Actions    []Action           `json:"actions"`
	Checks     []Check            `json:"checks"`
}

type Limits struct {
	Title        int `json:"title_bytes"`
	Short        int `json:"short_letters"`
	Advised      int `json:"title_letters_advised"`
	Text         int `json:"text_bytes"`
	Inline       int `json:"inline_bytes"`
	InlineTotal  int `json:"inline_total_bytes"`
	Issue        int `json:"issue_bytes"`
	Blob         int `json:"blob_bytes"`
	ClaimHours   int `json:"claim_hours"`
	IndexDays    int `json:"index_days"`
	CarriedHours int `json:"carried_claim_hours"`
}

type Named struct {
	Name string `json:"name"`
	Say  string `json:"say"`
}

type Type struct {
	Name   string   `json:"name"`
	DoneBy []string `json:"done_by,omitempty"`
	Say    string   `json:"say"`
}

type Result struct {
	Name   string   `json:"name"`
	Proofs []string `json:"proofs"`
	Say    string   `json:"say"`
}

type Field struct {
	Name     string              `json:"name"`
	Kind     string              `json:"kind"`
	Of       string              `json:"of,omitempty"`
	Required bool                `json:"required,omitempty"`
	Only     map[string][]string `json:"only,omitempty"`
	Change   *Change             `json:"change,omitempty"`
	Say      string              `json:"say"`
}

type Change struct {
	In []string `json:"in"`
	By []string `json:"by"`
}

type Action struct {
	Name    string   `json:"name"`
	From    []string `json:"from"`
	To      string   `json:"to,omitempty"`
	By      []string `json:"by"`
	Types   []string `json:"types,omitempty"`
	Results []string `json:"results,omitempty"`
	Writes  []string `json:"writes"`
	Say     string   `json:"say"`
}

type Check struct {
	Name string `json:"name"`
	When string `json:"when,omitempty"`
	Say  string `json:"say"`
}

func Load() (*Spec, error) {
	var s Spec
	d := json.NewDecoder(bytes.NewReader(specJSON))
	d.DisallowUnknownFields()
	if err := d.Decode(&s); err != nil {
		return nil, fmt.Errorf("spec.json: %w", err)
	}
	return &s, nil
}

func (s *Spec) names(list string) []string {
	var from []Named
	switch list {
	case "types":
		for _, t := range s.Types {
			from = append(from, Named{t.Name, t.Say})
		}
	case "states":
		from = s.States
	case "proofs":
		from = s.Proofs
	case "priorities":
		from = s.Priorities
	case "verdicts":
		from = s.Verdicts
	case "parties":
		from = s.Parties
	case "results":
		for _, r := range s.Results {
			from = append(from, Named{r.Name, r.Say})
		}
	}
	out := make([]string, len(from))
	for i, n := range from {
		out[i] = n.Name
	}
	return out
}

func (s *Spec) proofsOf(kind, result string) []string {
	i := slices.IndexFunc(s.Types, func(t Type) bool { return t.Name == kind })
	if result == "done" && i >= 0 && s.Types[i].DoneBy != nil {
		return s.Types[i].DoneBy
	}
	i = slices.IndexFunc(s.Results, func(r Result) bool { return r.Name == result })
	if i < 0 {
		return nil
	}
	return s.Results[i].Proofs
}

func (s *Spec) action(name string) Action {
	i := slices.IndexFunc(s.Actions, func(a Action) bool { return a.Name == name })
	if i < 0 {
		return Action{}
	}
	return s.Actions[i]
}
