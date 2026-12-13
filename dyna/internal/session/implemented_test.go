package session

import (
	"reflect"
	"sort"
	"testing"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/console"
)

// Every console dyna drives has its command line listed, so `dyna runtime check` knows what a description must not
// call; and every listed one is driven.
func TestEveryImplementationHasItsCommandLineListedForTheCheck(t *testing.T) {
	var clis []string
	for name := range console.CLIs {
		clis = append(clis, name)
	}
	sort.Strings(clis)
	if got := Implemented(); !reflect.DeepEqual(got, clis) {
		t.Fatalf("implementations %v, command lines listed for %v", got, clis)
	}
}
