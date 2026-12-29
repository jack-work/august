package figaro

import (
	"slices"
	"strings"
	"testing"
)

// figaro lists a role as @name, or as @id when it has no name; its history
// gives the name alone. An issue holds the name alone.
func TestRoleNames(t *testing.T) {
	got := RoleNames([]string{"@Mill Lead", "@" + strings.Repeat("0a", 16), "@0a0a0", "Mill Reader", "@"})
	if want := []string{"Mill Lead", "Mill Reader"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}
