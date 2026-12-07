package semver

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Release is a version that may carry a pre-release part, as the plugin cache names its folders
// ("0.2.0-beta.15"). Parse refuses such a version on purpose (dyna's own versions and the plugin's ranges are plain
// MAJOR.MINOR.PATCH); a Release is only for putting folder names in order.
type Release struct {
	Version
	// Pre is the dot-separated parts after the "-", empty for a plain version.
	Pre []string
}

var releaseRe = regexp.MustCompile(`^v?(\d+)\.(\d+)\.(\d+)(?:-([0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*))?(?:\+[0-9A-Za-z.-]+)?$`)

// ParseRelease reads "1.2.3", "v1.2.3" and "1.2.3-beta.15" (build metadata after a "+" is dropped).
func ParseRelease(s string) (Release, error) {
	m := releaseRe.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return Release{}, fmt.Errorf("「%s」不是 主.次.修（可带 -预发布）的版本号", s)
	}
	n := func(x string) int { v, _ := strconv.Atoi(x); return v }
	r := Release{Version: Version{n(m[1]), n(m[2]), n(m[3])}}
	if m[4] != "" {
		r.Pre = strings.Split(m[4], ".")
	}
	return r, nil
}

func (r Release) String() string {
	if len(r.Pre) == 0 {
		return r.Version.String()
	}
	return r.Version.String() + "-" + strings.Join(r.Pre, ".")
}

func numeric(s string) (int, bool) {
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, false
		}
	}
	n, err := strconv.Atoi(s)
	return n, err == nil
}

// Compare orders releases the way semver does: the three numbers first; at the same three numbers a plain version is
// above any pre-release of it; two pre-releases compare part by part, numbers as numbers (beta.9 below beta.15),
// words as text, a number below a word, and the one with fewer parts below the one that goes on.
func (r Release) Compare(o Release) int {
	if c := r.Version.Compare(o.Version); c != 0 {
		return c
	}
	switch {
	case len(r.Pre) == 0 && len(o.Pre) == 0:
		return 0
	case len(r.Pre) == 0:
		return 1
	case len(o.Pre) == 0:
		return -1
	}
	for i := 0; i < len(r.Pre) && i < len(o.Pre); i++ {
		a, b := r.Pre[i], o.Pre[i]
		an, aNum := numeric(a)
		bn, bNum := numeric(b)
		switch {
		case aNum && bNum:
			if an != bn {
				if an < bn {
					return -1
				}
				return 1
			}
		case aNum:
			return -1
		case bNum:
			return 1
		default:
			if c := strings.Compare(a, b); c != 0 {
				return c
			}
		}
	}
	switch {
	case len(r.Pre) < len(o.Pre):
		return -1
	case len(r.Pre) > len(o.Pre):
		return 1
	}
	return 0
}
