package canvas

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"
)

const inlineAssetFoldThreshold = 256

// reDataURL matches data: URLs in double quotes, single quotes, or unquoted CSS url(...).
var (
	reDataURL     = regexp.MustCompile(`"(data:[^"]+)"|'(data:[^']+)'|url\(\s*(data:[^\s)'"]+)\s*\)`)
	reAssetHandle = regexp.MustCompile(`asset:[^\s"'();,]+;sha256=[0-9a-f]{24};bytes=[0-9]+`)
)

type dataURLMatch struct {
	start int
	end   int
	url   string
}

func findDataURLMatches(s string) []dataURLMatch {
	var out []dataURLMatch
	for _, ix := range reDataURL.FindAllStringSubmatchIndex(s, -1) {
		for g := 1; g <= 3; g++ {
			if ix[2*g] >= 0 {
				out = append(out, dataURLMatch{start: ix[2*g], end: ix[2*g+1], url: s[ix[2*g]:ix[2*g+1]]})
				break
			}
		}
	}
	return out
}

func countLongInlineAssets(s string) int {
	n := 0
	for _, m := range findDataURLMatches(s) {
		if utf8.RuneCountInString(m.url) > inlineAssetFoldThreshold {
			n++
		}
	}
	return n
}

func dataURLToHandle(raw string) string {
	body := raw[len("data:"):]
	meta, payload, ok := strings.Cut(body, ",")
	if !ok {
		return raw
	}
	isBase64 := false
	if strings.HasSuffix(strings.ToLower(meta), ";base64") {
		isBase64 = true
		meta = meta[:len(meta)-len(";base64")]
	}
	mime := strings.TrimSpace(meta)
	if semi := strings.IndexByte(mime, ';'); semi >= 0 {
		mime = strings.TrimSpace(mime[:semi])
	}
	if mime == "" {
		mime = "text/plain"
	} else {
		mime = strings.ToLower(mime)
	}
	var decoded []byte
	if isBase64 {
		unescaped := payload
		if u, err := url.PathUnescape(payload); err == nil {
			unescaped = u
		}
		compact := strings.Map(func(r rune) rune {
			if r == ' ' || r == '\t' || r == '\r' || r == '\n' {
				return -1
			}
			return r
		}, unescaped)
		if b, err := base64.StdEncoding.DecodeString(compact); err == nil {
			decoded = b
		} else if b, err := base64.RawStdEncoding.DecodeString(compact); err == nil {
			decoded = b
		} else {
			decoded = []byte(unescaped)
		}
	} else {
		if unescaped, err := url.PathUnescape(payload); err == nil {
			decoded = []byte(unescaped)
		} else {
			decoded = []byte(payload)
		}
	}
	sum := sha256.Sum256(decoded)
	return fmt.Sprintf("asset:%s;sha256=%s;bytes=%d", mime, hex.EncodeToString(sum[:])[:24], len(decoded))
}

func foldInlineAssets(s string) string {
	matches := findDataURLMatches(s)
	if len(matches) == 0 {
		return s
	}
	var b strings.Builder
	last := 0
	for _, m := range matches {
		if utf8.RuneCountInString(m.url) <= inlineAssetFoldThreshold {
			continue
		}
		b.WriteString(s[last:m.start])
		b.WriteString(dataURLToHandle(m.url))
		last = m.end
	}
	b.WriteString(s[last:])
	return b.String()
}

func buildHandleMap(html string, preferred ...string) map[string]string {
	handles := map[string]string{}
	add := func(s string) {
		for _, m := range findDataURLMatches(s) {
			if utf8.RuneCountInString(m.url) <= inlineAssetFoldThreshold {
				continue
			}
			h := dataURLToHandle(m.url)
			if _, exists := handles[h]; !exists {
				handles[h] = m.url
			}
		}
	}
	for _, p := range preferred {
		add(p)
	}
	add(html)
	return handles
}

func restoreInlineAssets(s string, handles map[string]string) (string, error) {
	var missing []string
	seen := map[string]bool{}
	restored := reAssetHandle.ReplaceAllStringFunc(s, func(h string) string {
		if orig, ok := handles[h]; ok {
			return orig
		}
		if !seen[h] {
			seen[h] = true
			missing = append(missing, h)
		}
		return h
	})
	if len(missing) > 0 {
		return "", fmt.Errorf("片段包含源文件中不存在的未知资源句柄：%s", strings.Join(missing, ", "))
	}
	return restored, nil
}
