package seo

import "fmt"

// MergedGroup is the words of one keyword metrics answer that carry the same search volume, difficulty and cpc.
type MergedGroup struct {
	SearchVolume      float64  `json:"searchVolume"`
	KeywordDifficulty float64  `json:"keywordDifficulty"`
	Cpc               float64  `json:"cpc"`
	Keywords          []string `json:"keywords"`
}

// MergedVolumes reads the raw answer of OpenSEO's get_keyword_metrics (an object with a `keywords` array, or that
// array itself) and groups the words whose search volume, difficulty and cpc are all filled in and all equal. Google
// Ads hands synonyms one shared number; the default answer repeats it for every word of the group. A group of one,
// a group whose volume is 0, and a row with any of the three empty (a missing field reads as empty) are left out: two
// small words that both lack a cpc meeting at the same volume and difficulty is a coincidence, not a merge.
// Groups come in the order their first word appears; the result is never nil.
func MergedVolumes(raw any) ([]MergedGroup, error) {
	rows, ok := raw.([]any)
	if !ok {
		if _, isObj := raw.(*Obj); !isObj {
			return nil, fmt.Errorf("顶层不是带 keywords 数组的对象，也不是行数组")
		}
		rows, ok = get(raw, "keywords").([]any)
		if !ok {
			return nil, fmt.Errorf("没有 keywords 数组")
		}
	}
	type key struct{ volume, difficulty, cpc float64 }
	index := map[key]int{}
	groups := []MergedGroup{}
	for _, row := range rows {
		volume, ok1 := get(row, "search_volume").(float64)
		difficulty, ok2 := get(row, "keyword_difficulty").(float64)
		cpc, ok3 := get(row, "cpc").(float64)
		word, ok4 := get(row, "keyword").(string)
		if !ok1 || !ok2 || !ok3 || !ok4 || volume <= 0 {
			continue
		}
		k := key{volume, difficulty, cpc}
		i, seen := index[k]
		if !seen {
			i = len(groups)
			index[k] = i
			groups = append(groups, MergedGroup{SearchVolume: volume, KeywordDifficulty: difficulty, Cpc: cpc, Keywords: []string{}})
		}
		groups[i].Keywords = append(groups[i].Keywords, word)
	}
	merged := []MergedGroup{}
	for _, g := range groups {
		if len(g.Keywords) >= 2 {
			merged = append(merged, g)
		}
	}
	return merged, nil
}
