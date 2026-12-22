package pr

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/githubapp"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/nexterr"
)

// Exit code of `pr checks` when the wait ran out, the code timeout(1) uses (as `agent claude run` does).
const exitTimeout = 124

const (
	defaultChecksTimeout = 30 * time.Minute
	noChecksGrace        = 60 * time.Second
	checksPollEvery      = 15 * time.Second // fixed: how often the checks are asked for is not a parameter
)

func (d Deps) now() time.Time {
	if d.Now != nil {
		return d.Now()
	}
	return time.Now()
}

func (d Deps) sleep(t time.Duration) {
	if d.Sleep != nil {
		d.Sleep(t)
		return
	}
	time.Sleep(t)
}

// check is one entry parsed from PR statusCheckRollup; bucket classifies the state into
// pass, fail, pending, skipping or cancel.
type check struct {
	Name        string
	Bucket      string
	Link        string
	CompletedAt time.Time
}

type prSnapshot struct {
	HeadRefOid     string `json:"headRefOid"`
	HeadRefName    string `json:"headRefName"`
	HeadRepository struct {
		Name string `json:"name"`
	} `json:"headRepository"`
	HeadRepositoryOwner struct {
		Login string `json:"login"`
	} `json:"headRepositoryOwner"`
	StatusCheckRollup []rollupEntry `json:"statusCheckRollup"`
}

func (s prSnapshot) headRepo(fallback string) string {
	if s.HeadRepositoryOwner.Login != "" && s.HeadRepository.Name != "" {
		return s.HeadRepositoryOwner.Login + "/" + s.HeadRepository.Name
	}
	return fallback
}

type rollupEntry struct {
	Typename    string `json:"__typename"`
	Name        string `json:"name"`
	Status      string `json:"status"`
	Conclusion  string `json:"conclusion"`
	DetailsURL  string `json:"detailsUrl"`
	CompletedAt string `json:"completedAt"`
	Context     string `json:"context"`
	State       string `json:"state"`
	TargetURL   string `json:"targetUrl"`
	CreatedAt   string `json:"createdAt"`
}

func parseRFC3339(s string) time.Time {
	if s == "" {
		return time.Time{}
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil || t.IsZero() {
		return time.Time{}
	}
	return t
}

func (e rollupEntry) toCheck() check {
	if e.Typename == "StatusContext" || (e.Name == "" && e.Context != "") {
		bucket := "pending"
		switch strings.ToUpper(e.State) {
		case "SUCCESS":
			bucket = "pass"
		case "FAILURE", "ERROR":
			bucket = "fail"
		}
		var comp time.Time
		if bucket == "pass" {
			comp = parseRFC3339(e.CreatedAt)
		}
		return check{
			Name:        e.Context,
			Bucket:      bucket,
			Link:        e.TargetURL,
			CompletedAt: comp,
		}
	}
	bucket := "pending"
	if strings.EqualFold(e.Status, "COMPLETED") {
		switch strings.ToUpper(e.Conclusion) {
		case "SUCCESS", "NEUTRAL":
			bucket = "pass"
		case "SKIPPED":
			bucket = "skipping"
		case "CANCELLED":
			bucket = "cancel"
		case "FAILURE", "TIMED_OUT", "ACTION_REQUIRED", "STARTUP_FAILURE", "STALE":
			bucket = "fail"
		}
	}
	return check{
		Name:        e.Name,
		Bucket:      bucket,
		Link:        e.DetailsURL,
		CompletedAt: parseRFC3339(e.CompletedAt),
	}
}

// Verdict is how the wait ended.
type Verdict string

const (
	Green   Verdict = "green"
	Red     Verdict = "red"
	Pending Verdict = "pending"
	None    Verdict = "none"
	Timeout Verdict = "timeout"
)

func classifyChecks(checks []check) (failed, pending []check) {
	for _, c := range checks {
		switch c.Bucket {
		case "fail", "cancel":
			failed = append(failed, c)
		case "pass", "skipping":
		default:
			pending = append(pending, c)
		}
	}
	return failed, pending
}

func checksSignature(checks []check) string {
	parts := make([]string, len(checks))
	for i, c := range checks {
		parts[i] = c.Name + "\x00" + c.Bucket
	}
	sort.Strings(parts)
	return strings.Join(parts, "\n")
}

func allCompletedBeforeGrace(checks []check, now time.Time) bool {
	if len(checks) == 0 {
		return false
	}
	var latest time.Time
	for _, c := range checks {
		if c.CompletedAt.IsZero() {
			return false
		}
		if c.CompletedAt.After(latest) {
			latest = c.CompletedAt
		}
	}
	return now.Sub(latest) >= noChecksGrace
}

func (d Deps) readPRSnapshot(repo, pr string) (prSnapshot, error) {
	out, err := d.gh()([]string{
		"pr", "view", pr, "--repo", repo,
		"--json", "headRefOid,headRefName,headRepository,headRepositoryOwner,statusCheckRollup",
	}, "", nil)
	if err != nil {
		return prSnapshot{}, err
	}
	var snap prSnapshot
	if jerr := json.Unmarshal([]byte(strings.TrimSpace(out)), &snap); jerr != nil {
		return prSnapshot{}, fmt.Errorf("gh pr view 的回答读不懂：%q", out)
	}
	return snap, nil
}

func (d Deps) readHeadRefSHA(headRepo, headRefName string) (string, error) {
	if headRepo == "" || headRefName == "" {
		return "", nil
	}
	// Preserve slashes in branch names like issue/803-foo.
	endpoint := "repos/" + headRepo + "/git/ref/heads/" + strings.ReplaceAll(url.PathEscape(headRefName), "%2F", "/")
	out, err := d.gh()([]string{"api", endpoint}, "", nil)
	if err != nil {
		var ge *githubapp.GHError
		if errors.As(err, &ge) && (strings.Contains(ge.Stderr, "404") || strings.Contains(ge.Stderr, "Not Found")) {
			return "", nil
		}
		return "", err
	}
	var payload struct {
		Object struct {
			SHA string `json:"sha"`
		} `json:"object"`
	}
	if jerr := json.Unmarshal([]byte(strings.TrimSpace(out)), &payload); jerr != nil {
		return "", fmt.Errorf("git ref 的回答读不懂：%q", out)
	}
	return strings.TrimSpace(payload.Object.SHA), nil
}

func parseGitHubRepo(remoteURL string) string {
	s := strings.TrimSpace(remoteURL)
	if s == "" {
		return ""
	}
	var path string
	if strings.Contains(s, "://") {
		u, err := url.Parse(s)
		if err != nil || u.RawQuery != "" || u.Fragment != "" || u.RawPath != "" {
			return ""
		}
		port := u.Port()
		switch strings.ToLower(u.Scheme) {
		case "https":
			if port != "" && port != "443" {
				return ""
			}
		case "ssh":
			if port != "" && port != "22" && port != "443" {
				return ""
			}
		default:
			return ""
		}
		if !strings.EqualFold(u.Hostname(), "github.com") {
			return ""
		}
		path = strings.TrimPrefix(u.Path, "/")
	} else {
		host, p, ok := strings.Cut(s, ":")
		if !ok || strings.Contains(host, "/") {
			return ""
		}
		if user, h, hasAt := strings.Cut(host, "@"); hasAt {
			if user == "" || strings.ContainsAny(h, "@:") {
				return ""
			}
			host = h
		}
		if !strings.EqualFold(host, "github.com") {
			return ""
		}
		path = strings.TrimPrefix(p, "/")
	}
	path = strings.TrimSuffix(path, "/")
	path = strings.TrimSuffix(path, ".git")
	parts := strings.Split(path, "/")
	if len(parts) != 2 {
		return ""
	}
	owner, name := parts[0], parts[1]
	if owner == "." || owner == ".." || name == "." || name == ".." {
		return ""
	}
	repo := owner + "/" + name
	if !repoRe.MatchString(repo) {
		return ""
	}
	return repo
}

func (d Deps) localRemoteHeadSHA(headRepo, headRefName string) string {
	if headRepo == "" || headRefName == "" {
		return ""
	}
	remoteURL, err := d.git("remote", "get-url", "origin")
	if err != nil {
		return ""
	}
	if !strings.EqualFold(parseGitHubRepo(remoteURL), headRepo) {
		return ""
	}
	sha, err := d.git("rev-parse", "--verify", "refs/remotes/origin/"+headRefName)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(sha)
}

func (d Deps) resolveExpectedHead(headRepo, headRefName string) (string, error) {
	remoteSHA, err := d.readHeadRefSHA(headRepo, headRefName)
	if err != nil {
		return "", err
	}
	localSHA := d.localRemoteHeadSHA(headRepo, headRefName)
	if localSHA != "" {
		if remoteSHA == "" {
			return localSHA, nil
		}
		if remoteSHA != localSHA {
			if _, aerr := d.git("merge-base", "--is-ancestor", remoteSHA, localSHA); aerr == nil {
				return localSHA, nil
			}
		}
	}
	return remoteSHA, nil
}

func (d Deps) hasActiveCheckSuite(repo, sha string) (bool, error) {
	if sha == "" {
		return false, nil
	}
	out, err := d.gh()([]string{"api", "repos/" + repo + "/commits/" + sha + "/check-suites?per_page=100"}, "", nil)
	if err != nil {
		return false, err
	}
	var payload struct {
		CheckSuites []struct {
			Status               string `json:"status"`
			LatestCheckRunsCount int    `json:"latest_check_runs_count"`
		} `json:"check_suites"`
	}
	if jerr := json.Unmarshal([]byte(strings.TrimSpace(out)), &payload); jerr != nil {
		return false, fmt.Errorf("check-suites 的回答读不懂：%q", out)
	}
	for _, s := range payload.CheckSuites {
		if s.LatestCheckRunsCount > 0 && !strings.EqualFold(s.Status, "completed") {
			return true, nil
		}
	}
	return false, nil
}

const (
	checksUse   = "checks [owner/repo] <pr>"
	checksUsage = "checks [owner/repo] <pr> [--timeout <时长>] [--no-wait]"
)

func (d Deps) checksCommand() *cobra.Command {
	c := leaf(checksUse, "等 PR 当前 head 的检查跑完，或加 --no-wait 立刻看一次当前快照（省略 owner/repo 从 origin 推导）。第一行打印结论：green（全过，skipped 算过，退出 0）、red（有失败或取消，列出名字和链接，退出 1）、pending（仅 --no-wait：仍有进行中，列出名字和链接，退出 0）、none（无检查，等时需 60 秒内无检查，退出 0）、timeout（默认 30 分钟，退出 124）",
		"dyna pr view <owner/repo> <pr>",
		func(cmd *cobra.Command, args []string) error {
			noWait, _ := cmd.Flags().GetBool("no-wait")
			if noWait && cmd.Flags().Changed("timeout") {
				return usage(checksUsage + "（--no-wait 和 --timeout 不能同时传）")
			}
			repo, pr, err := d.resolveRepoAndPR(checksUsage, args)
			if err != nil {
				return err
			}
			if noWait {
				return d.checkSnapshotOnce(repo, pr)
			}
			timeout, _ := cmd.Flags().GetDuration("timeout")
			return d.waitForChecks(repo, pr, timeout)
		})
	c.Flags().Duration("timeout", defaultChecksTimeout, "等多久（如 30m、90s）；到时还有检查没跑完就是 timeout")
	c.Flags().Bool("no-wait", false, "只拉一次当前检查快照并立刻返回，不等待、不轮询（不能和 --timeout 同时传）")
	return c
}

func (d Deps) checkSnapshotOnce(repo, pr string) error {
	snap, err := d.readPRSnapshot(repo, pr)
	if err != nil {
		return err
	}
	checks := make([]check, 0, len(snap.StatusCheckRollup))
	for _, e := range snap.StatusCheckRollup {
		checks = append(checks, e.toCheck())
	}
	failed, pending := classifyChecks(checks)
	switch {
	case len(failed) > 0:
		d.printVerdict(Red, failed)
		return &nexterr.Exit{Code: 1}
	case len(pending) > 0:
		d.printVerdict(Pending, pending)
		return nil
	case len(checks) == 0:
		d.printVerdict(None, nil)
		return nil
	default:
		d.printVerdict(Green, nil)
		return nil
	}
}

func (d Deps) waitForChecks(repo, pr string, timeout time.Duration) error {
	if timeout <= 0 {
		return usage(checksUsage + "（--timeout 要大于 0）")
	}
	start := d.now()
	var (
		expectedHead  string
		headResolved  bool
		lastHead      string
		headMatchedAt time.Time
		lastGreenSig  string
	)
	for {
		snap, err := d.readPRSnapshot(repo, pr)
		if err != nil {
			return err
		}
		headRepo := snap.headRepo(repo)
		if !headResolved || (expectedHead != "" && snap.HeadRefOid != expectedHead) {
			resolved, err := d.resolveExpectedHead(headRepo, snap.HeadRefName)
			if err != nil {
				return err
			}
			if resolved != "" {
				expectedHead = resolved
			}
			headResolved = true
		}

		now := d.now()
		totalElapsed := now.Sub(start)

		var listed []check
		if expectedHead != "" && snap.HeadRefOid != expectedHead {
			lastHead = ""
			headMatchedAt = time.Time{}
			lastGreenSig = ""
		} else {
			if snap.HeadRefOid != lastHead {
				lastHead = snap.HeadRefOid
				headMatchedAt = now
				lastGreenSig = ""
			}
			headElapsed := now.Sub(headMatchedAt)
			checks := make([]check, 0, len(snap.StatusCheckRollup))
			for _, e := range snap.StatusCheckRollup {
				checks = append(checks, e.toCheck())
			}
			failed, pending := classifyChecks(checks)
			switch {
			case len(failed) > 0:
				d.printVerdict(Red, failed)
				return &nexterr.Exit{Code: 1}
			case len(checks) == 0:
				lastGreenSig = ""
				if headElapsed >= noChecksGrace {
					d.printVerdict(None, nil)
					return nil
				}
			case len(pending) > 0:
				lastGreenSig = ""
				listed = pending
			default:
				activeSuite, err := d.hasActiveCheckSuite(repo, snap.HeadRefOid)
				if err != nil {
					return err
				}
				if activeSuite {
					lastGreenSig = ""
				} else if allCompletedBeforeGrace(checks, now) {
					d.printVerdict(Green, nil)
					return nil
				} else {
					sig := checksSignature(checks)
					if headElapsed >= noChecksGrace && lastGreenSig == sig {
						d.printVerdict(Green, nil)
						return nil
					}
					lastGreenSig = sig
				}
			}
		}

		if totalElapsed >= timeout {
			d.printVerdict(Timeout, listed)
			return &nexterr.Exit{Code: exitTimeout}
		}
		d.sleep(min(checksPollEvery, timeout-totalElapsed))
	}
}

// printVerdict writes the verdict on the first line, then one line per check it names.
func (d Deps) printVerdict(v Verdict, listed []check) {
	lines := []string{string(v)}
	for _, c := range listed {
		line := "- " + c.Name
		if c.Link != "" {
			line += " " + c.Link
		}
		lines = append(lines, line)
	}
	d.println(lines...)
}
