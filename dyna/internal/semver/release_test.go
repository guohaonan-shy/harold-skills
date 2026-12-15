package semver

import "testing"

func mustR(t *testing.T, s string) Release {
	t.Helper()
	r, err := ParseRelease(s)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestPreReleaseNumbersCompareAsNumbers(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want int
	}{
		{"0.2.0-beta.15", "0.2.0-beta.9", 1},
		{"0.2.0-beta.9", "0.2.0-beta.12", -1},
		{"0.2.0-beta.3", "0.2.0-beta.3", 0},
		{"0.2.0", "0.2.0-beta.15", 1},              // the release is above its own betas
		{"0.2.0-beta.1", "0.1.45", 1},              // three numbers first
		{"0.2.0-alpha.9", "0.2.0-beta.1", -1},      // words as text
		{"0.2.0-beta", "0.2.0-beta.1", -1},         // fewer parts below
		{"0.2.0-1", "0.2.0-beta", -1},              // a number below a word
		{"v0.1.3", "0.1.12", -1},                   // a leading v is dropped
		{"0.2.0-beta.1+build5", "0.2.0-beta.1", 0}, // build metadata is not compared
		{"1.0.0-rc.1", "1.0.0-beta.11", 1},         // words as text again
		{"0.0.10", "0.0.9", 1},
	} {
		if got := mustR(t, c.a).Compare(mustR(t, c.b)); got != c.want {
			t.Errorf("%s vs %s: %d want %d", c.a, c.b, got, c.want)
		}
	}
	if mustR(t, "v0.2.0-beta.15").String() != "0.2.0-beta.15" {
		t.Fatal("string form")
	}
	for _, bad := range []string{"", "1.2", "next", "1.2.x", "1.2.3-", "1.2.3-beta..1"} {
		if _, err := ParseRelease(bad); err == nil {
			t.Errorf("%q parsed", bad)
		}
	}
}
