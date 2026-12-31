package august

import (
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestStoredShape(t *testing.T) {
	s := loadSpec(t)
	world, stored := readJSON[World](t, "testdata/world.json"), readJSON[World](t, "testdata/stored.json")
	if len(world) == 0 || len(world) != len(stored) {
		t.Fatalf("%d forms and %d stored", len(world), len(stored))
	}
	for form := range world {
		if got := s.Encode(world[form]); !reflect.DeepEqual(got, stored[form]) {
			t.Errorf("%s is stored as %v, want %v", form, got, stored[form])
		}
		if got := s.Decode(stored[form]); !reflect.DeepEqual(got, world[form]) {
			t.Errorf("%s reads as %v, want %v", form, got, world[form])
		}
	}
}

// What is stored in another way must come back to the form untouched, and the
// validator must name it.
func TestWhatIsStoredOtherwise(t *testing.T) {
	s := loadSpec(t)
	form := "@00000000000000000000000000000b01"
	for _, r := range []struct {
		name, path string
		value      any
		rule       string
	}{
		{"a state in small letters", "/august/state", "claimed", "wrong_kind"},
		{"a state nobody knows", "/august/state", "PARKED", "wrong_kind"},
		{"a child without its wrapping", "/august/children/0000000000e1", map[string]any{"id": "0000000000e1", "title": "Sweep"}, "unknown_field"},
		{"a text and a blob at once", "/august/text_blob", map[string]any{"blob": "@00000000000000000000000000000c01"}, "unknown_field"},
		{"a blob under the name of a text", "/august/text", map[string]any{"blob": "@00000000000000000000000000000c01"}, "unknown_field"},
		{"a pointer in the wrapping of an item", "/august/children/0000000000e1", map[string]any{"item": map[string]any{"form": "@00000000000000000000000000000b04"}}, "unknown_field"},
		{"a signpost that says more", "/august/children/0000000000e1", map[string]any{"form": "@00000000000000000000000000000b04", "moved": true, "why": "x"}, "unknown_field"},
		{"a field of another tool", "/august/next_action", "grease", "unknown_field"},
	} {
		t.Run(r.name, func(t *testing.T) {
			w := readJSON[World](t, "testdata/stored.json")
			patch(t, w, map[string]any{form + r.path: r.value})
			read := s.Decode(w[form])
			if got := s.Encode(read); !reflect.DeepEqual(got, w[form]) {
				t.Errorf("goes back as %v, want %v", got, w[form])
			}
			breaks := s.Check(World{form: read}, nil).Breaks
			if !slices.ContainsFunc(breaks, func(b Break) bool { return b.Rule == r.rule }) {
				t.Errorf("breaks %v, want %s", breaks, r.rule)
			}
		})
	}
}

var (
	protoOpen  = regexp.MustCompile(`^\s*(message|enum) (\w+) \{`)
	protoField = regexp.MustCompile(`^\s*(?:optional |repeated )?(map<string, [\w.]+>|[\w.]+) (\w+) = \d+(?: \[json_name = "(\w+)"\])?;`)
	protoValue = regexp.MustCompile(`^\s*([A-Z_]+) = (\d+);`)
)

func readProto(t *testing.T) (fields, enums map[string][]string) {
	t.Helper()
	raw, err := os.ReadFile("proto/august/v1/issue.proto")
	if err != nil {
		t.Fatal(err)
	}
	fields, enums = map[string][]string{}, map[string][]string{}
	var open []string
	for _, line := range strings.Split(string(raw), "\n") {
		at := strings.Join(open, ".")
		if m := protoOpen.FindStringSubmatch(line); m != nil {
			open = append(open, m[2])
		} else if strings.TrimSpace(line) == "}" {
			open = open[:len(open)-1]
		} else if m := protoValue.FindStringSubmatch(line); m != nil && m[2] != "0" {
			enums[at] = append(enums[at], m[1])
		} else if m := protoField.FindStringSubmatch(line); m != nil {
			if strings.Contains(m[2], "_") && m[3] != m[2] {
				t.Errorf("%s.%s has no json_name of its own", at, m[2])
			}
			fields[at] = append(fields[at], m[2])
		}
	}
	return fields, enums
}

func TestProtoAndSpecNameTheSame(t *testing.T) {
	s := loadSpec(t)
	fields, enums := readProto(t)
	for shape, message := range map[string]string{
		"issue": "Issue", "role": "Role", "actor": "Actor", "asked": "Asked", "claim": "Claim", "close": "Close",
		"proof": "Proof", "praxis": "Praxis", "comment": "Comment", "carried": "Carried", "blob_ref": "BlobRef",
		"blob": "Blob", "index": "Index", "entry": "Entry", "beside": "Beside", "single": "Single", "told": "Told",
		"waits": "Waits", "waiting": "Waiting", "hearer": "Hearer", "untold": "Untold",
	} {
		var want []string
		for _, f := range s.Shapes[shape] {
			want = append(want, f.Name)
			if f.Kind == "text" {
				want = append(want, f.Name+blobSuffix)
			}
		}
		if shape == "issue" {
			want = append(want, "ext")
		}
		sameNames(t, message, fields[message], want)
	}
	for list, enum := range map[string]string{
		"types": "Issue.Type", "states": "Standing.State", "priorities": "Issue.Priority", "verdicts": "Issue.Verdict",
		"results": "Close.Result", "proofs": "Proof.Kind",
	} {
		var want []string
		for _, name := range s.names(list) {
			want = append(want, enumName(name))
		}
		sameNames(t, enum, enums[enum], want)
	}
}

func sameNames(t *testing.T, what string, got, want []string) {
	t.Helper()
	got, want = slices.Sorted(slices.Values(got)), slices.Sorted(slices.Values(want))
	if len(got) == 0 || !slices.Equal(got, want) {
		t.Errorf("%s: the proto has %v, the spec %v", what, got, want)
	}
}
