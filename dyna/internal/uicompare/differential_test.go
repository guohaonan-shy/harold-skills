package uicompare

import (
	"encoding/json"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// The names a matrix gives anchors (and the property names) are put in order with LocaleCompare. For every pair
// of printable ASCII characters, and for short random strings, it gives the same sign as node's localeCompare.
func TestLocaleCompareAgreesWithNodesLocaleCompare(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	rng := rand.New(rand.NewSource(11))
	var alphabet []rune
	for r := rune(0x20); r < 0x7f; r++ {
		alphabet = append(alphabet, r)
	}
	var pairs [][2]string
	for _, a := range alphabet {
		for _, b := range alphabet {
			pairs = append(pairs, [2]string{string(a), string(b)})
		}
	}
	for i := 0; i < 600; i++ {
		mk := func() string {
			n := 1 + rng.Intn(5)
			var s []rune
			for j := 0; j < n; j++ {
				// mostly the letters, digits and separators names are made of
				pool := []rune("abcABC019-_. ")
				if rng.Intn(4) == 0 {
					pool = alphabet
				}
				s = append(s, pool[rng.Intn(len(pool))])
			}
			return string(s)
		}
		pairs = append(pairs, [2]string{mk(), mk()})
	}
	raw, _ := json.Marshal(pairs)
	in := filepath.Join(t.TempDir(), "pairs.json")
	if err := os.WriteFile(in, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(node, "-e",
		`const p = JSON.parse(require('fs').readFileSync(process.argv[1], 'utf8')); console.log(JSON.stringify(p.map(([a, b]) => Math.sign(a.localeCompare(b)))))`, in).Output()
	if err != nil {
		t.Fatal(err)
	}
	var want []int
	if err := json.Unmarshal(out, &want); err != nil {
		t.Fatal(err)
	}
	bad := 0
	for i, p := range pairs {
		if got := LocaleCompare(p[0], p[1]); got != want[i] {
			if bad++; bad <= 10 {
				t.Errorf("%q vs %q: go %d, node %d", p[0], p[1], got, want[i])
			}
		}
	}
}
