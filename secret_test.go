package august

import (
	"strings"
	"testing"
)

func TestSecrets(t *testing.T) {
	for _, r := range readJSON[[]struct {
		Name   string
		Parts  []string
		Secret bool
	}](t, "testdata/secrets.json") {
		t.Run(r.Name, func(t *testing.T) {
			before := World{"@a": {"text": "old"}}
			after := World{"@a": {"text": "old", "comments": []any{map[string]any{"text": "It says " + strings.Join(r.Parts, "")}}}}
			if got := secretIn(before, after) != nil; got != r.Secret {
				t.Errorf("refused %v, want %v", got, r.Secret)
			}
			if secretIn(after, after) != nil {
				t.Error("what was there before is refused")
			}
		})
	}
}
