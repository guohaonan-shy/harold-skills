package seo

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// ChangesFileName is the local append-only JSONL ledger of live SEO changes under a project's records directory.
const ChangesFileName = "changes.jsonl"

var dateRe = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

// LiveRecordRow is one URL of a verify-live check result stored in a ChangeRecord.
type LiveRecordRow struct {
	URL     string `json:"url"`
	Keyword any    `json:"keyword"`
	Status  bool   `json:"status"`
	Noindex bool   `json:"noindex"`
	Meta    bool   `json:"meta"`
	Sitemap bool   `json:"sitemap"`
}

// ChangeRecord is one JSONL line in <recordsDir>/changes.jsonl.
type ChangeRecord struct {
	Date   string          `json:"date"`
	Ref    string          `json:"ref,omitempty"`
	Status string          `json:"status"` // "pass" | "rollback"
	Pages  []LiveRecordRow `json:"pages"`
	Reason string          `json:"reason,omitempty"`
}

// LiveCheckFlags are the four boolean check results of a URL in a listed change row.
type LiveCheckFlags struct {
	Status  bool `json:"status"`
	Noindex bool `json:"noindex"`
	Meta    bool `json:"meta"`
	Sitemap bool `json:"sitemap"`
}

// ChangeRow is one flattened URL row printed by `dyna seo record list`.
type ChangeRow struct {
	Date    string         `json:"date"`
	Ref     string         `json:"ref,omitempty"`
	Status  string         `json:"status"`
	URL     string         `json:"url"`
	Keyword any            `json:"keyword"`
	Checks  LiveCheckFlags `json:"checks"`
	Reason  string         `json:"reason,omitempty"`
}

// RollbackURLStatus is the latest ledger state of a queried URL.
type RollbackURLStatus struct {
	URL          string `json:"url"`
	LastStatus   string `json:"lastStatus,omitempty"`
	LastDate     string `json:"lastDate,omitempty"`
	LastRef      string `json:"lastRef,omitempty"`
	FromRollback bool   `json:"fromRollback"`
}

// RollbackCheckResult is what `dyna seo record rollback-check` prints.
type RollbackCheckResult struct {
	ConsecutiveRollback bool                `json:"consecutiveRollback"`
	URLs                []RollbackURLStatus `json:"urls"`
}

// BuildChangeRecord turns a verify-live JSON object into a ChangeRecord ready to append to changes.jsonl.
// When status is empty, it is inferred from verdict ("pass" → "pass", "fail" → "rollback").
func BuildChangeRecord(result any, status, date, ref, reason string) (*ChangeRecord, error) {
	if !dateRe.MatchString(date) {
		return nil, fmt.Errorf("日期「%s」不是 YYYY-MM-DD", date)
	}
	verdict := orEmpty(get(result, "verdict"))
	if status == "" {
		switch verdict {
		case "pass":
			status = "pass"
		case "fail":
			status = "rollback"
		default:
			return nil, fmt.Errorf("verdict「%s」不能直接写入台账（只接受 pass 或 fail；未上线不留记录）", verdict)
		}
	}
	if status != "pass" && status != "rollback" {
		return nil, fmt.Errorf("--status 只能是 pass 或 rollback（收到「%s」）", status)
	}
	if status == "pass" && verdict != "pass" {
		return nil, fmt.Errorf("只有全过的自查结果才能记为 pass（当前 verdict：%s）", verdict)
	}
	pages, err := arrayOf(get(result, "pages"), "pages")
	if err != nil {
		return nil, err
	}
	rows := make([]LiveRecordRow, 0, len(pages))
	for _, p := range pages {
		row := LiveRecordRow{URL: strings.TrimSpace(orEmpty(get(p, "url"))), Keyword: orNil(get(p, "keyword"))}
		for _, item := range LiveItems {
			it := get(p, item)
			if _, isObj := it.(*Obj); !isObj {
				return nil, fmt.Errorf("pages 里缺少 %s 检查项", item)
			}
			ok := get(it, "ok") == true
			switch item {
			case "status":
				row.Status = ok
			case "noindex":
				row.Noindex = ok
			case "meta":
				row.Meta = ok
			case "sitemap":
				row.Sitemap = ok
			}
		}
		rows = append(rows, row)
	}
	return &ChangeRecord{
		Date:   date,
		Ref:    strings.TrimSpace(ref),
		Status: status,
		Pages:  rows,
		Reason: strings.TrimSpace(reason),
	}, nil
}

// ChangesPath is <recordsDir>/changes.jsonl.
func ChangesPath(recordsDir string) string {
	return filepath.Join(recordsDir, ChangesFileName)
}

// AppendChangeRecord appends rec as one JSON line to <recordsDir>/changes.jsonl, creating directories as needed.
func AppendChangeRecord(recordsDir string, rec *ChangeRecord) (string, error) {
	if err := os.MkdirAll(recordsDir, 0o755); err != nil {
		return "", fmt.Errorf("建不了台账目录 %s：%v", recordsDir, err)
	}
	path := ChangesPath(recordsDir)
	line, err := json.Marshal(rec)
	if err != nil {
		return "", err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return "", fmt.Errorf("写不了 %s：%v", path, err)
	}
	_, werr := f.Write(append(line, '\n'))
	cerr := f.Close()
	if werr != nil {
		return "", fmt.Errorf("写不了 %s：%v", path, werr)
	}
	if cerr != nil {
		return "", fmt.Errorf("写不了 %s：%v", path, cerr)
	}
	return path, nil
}

// ReadChangeRecords reads every ChangeRecord from <recordsDir>/changes.jsonl in append order.
// A missing file returns an empty slice and nil error.
func ReadChangeRecords(recordsDir string) ([]ChangeRecord, error) {
	path := ChangesPath(recordsDir)
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return []ChangeRecord{}, nil
		}
		return nil, fmt.Errorf("读不到 %s：%v", path, err)
	}
	defer f.Close()

	records := []ChangeRecord{}
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
	lineNo := 0
	for scanner.Scan() {
		lineNo++
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var rec ChangeRecord
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			return nil, fmt.Errorf("%s 第 %d 行不是合法 JSON：%v", path, lineNo, err)
		}
		records = append(records, rec)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("读不了 %s：%v", path, err)
	}
	return records, nil
}

// ListChanges lists flattened per-URL rows from <recordsDir>/changes.jsonl filtered by since (>= YYYY-MM-DD)
// and statusFilter ("pass" by default, "rollback", or "all").
func ListChanges(recordsDir, since, statusFilter string) ([]ChangeRow, error) {
	if since != "" && !dateRe.MatchString(since) {
		return nil, fmt.Errorf("--since 要 YYYY-MM-DD")
	}
	if statusFilter == "" {
		statusFilter = "pass"
	}
	if statusFilter != "pass" && statusFilter != "rollback" && statusFilter != "all" {
		return nil, fmt.Errorf("--status 只能是 pass、rollback 或 all（收到「%s」）", statusFilter)
	}
	records, err := ReadChangeRecords(recordsDir)
	if err != nil {
		return nil, err
	}
	rows := []ChangeRow{}
	for _, rec := range records {
		if since != "" && rec.Date < since {
			continue
		}
		if statusFilter != "all" && rec.Status != statusFilter {
			continue
		}
		for _, p := range rec.Pages {
			rows = append(rows, ChangeRow{
				Date:    rec.Date,
				Ref:     rec.Ref,
				Status:  rec.Status,
				URL:     p.URL,
				Keyword: p.Keyword,
				Checks: LiveCheckFlags{
					Status:  p.Status,
					Noindex: p.Noindex,
					Meta:    p.Meta,
					Sitemap: p.Sitemap,
				},
				Reason: rec.Reason,
			})
		}
	}
	return rows, nil
}

// CheckConsecutiveRollback inspects the latest ledger entry for each URL in urls. If any URL's most recent
// entry has status "rollback", ConsecutiveRollback is true.
func CheckConsecutiveRollback(recordsDir string, urls []string) (*RollbackCheckResult, error) {
	records, err := ReadChangeRecords(recordsDir)
	if err != nil {
		return nil, err
	}
	type latest struct {
		status string
		date   string
		ref    string
	}
	lastByURL := map[string]latest{}
	for _, rec := range records {
		for _, p := range rec.Pages {
			u := strings.TrimSpace(p.URL)
			if u != "" {
				lastByURL[u] = latest{status: rec.Status, date: rec.Date, ref: rec.Ref}
			}
		}
	}
	res := &RollbackCheckResult{URLs: make([]RollbackURLStatus, 0, len(urls))}
	for _, raw := range urls {
		u := strings.TrimSpace(raw)
		if u == "" {
			continue
		}
		st := RollbackURLStatus{URL: u}
		if l, ok := lastByURL[u]; ok {
			st.LastStatus = l.status
			st.LastDate = l.date
			st.LastRef = l.ref
			st.FromRollback = l.status == "rollback"
		}
		if st.FromRollback {
			res.ConsecutiveRollback = true
		}
		res.URLs = append(res.URLs, st)
	}
	return res, nil
}
