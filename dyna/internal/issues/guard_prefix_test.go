package issues

import (
	"testing"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/bypass"
)

// The hand-written command table cannot import this package, so it holds its own copy of the status label prefix.
func TestTheBypassTableAndTheIssuesModuleAgreeOnTheStatusLabelPrefix(t *testing.T) {
	if bypass.StatusLabelPrefix != Prefix {
		t.Fatalf("bypass has %q, issues has %q", bypass.StatusLabelPrefix, Prefix)
	}
}
