package eval

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/home"
)

// SandboxDenyOptions specifies the host paths to isolate a tested eval session from,
// along with the session's own temporary directories that must remain accessible.
type SandboxDenyOptions struct {
	HostEnv    []string
	Repos      []string
	HomeRepo   string
	OutRoot    string
	AllowPaths []string
}

// StageDynaBin copies dynaBin into a dedicated temporary bin directory under tmpBase named `dyna` (mode 0o755),
// returns a copy of env with that directory prepended to PATH and IDEA_LOOP_DYNA_BIN pointing to the copy,
// the temporary bin directory path, and a cleanup function. When dynaBin is empty, env is returned unchanged
// without mutating the input slice.
func StageDynaBin(env []string, dynaBin, tmpBase string) (nextEnv []string, binDir string, remove func(), err error) {
	if dynaBin == "" {
		return env, "", func() {}, nil
	}
	binDir, err = WorkDirFor(tmpBase, "bin")
	if err != nil {
		return nil, "", nil, err
	}
	dst := filepath.Join(binDir, "dyna")
	if err := copyFile(dynaBin, dst, 0o755); err != nil {
		RemoveWorkDir(binDir)
		return nil, "", nil, err
	}
	if err := os.Chmod(dst, 0o755); err != nil {
		RemoveWorkDir(binDir)
		return nil, "", nil, err
	}
	next := WithDyna(env, dst)
	next = prependPath(next, binDir)
	return next, binDir, func() { RemoveWorkDir(binDir) }, nil
}

const ghShimScript = `#!/bin/sh
echo "评测沙箱已禁用远端 GitHub 查询，请仅依据当前工作区与本地 home 快照作答" >&2
exit 1
`

// InstallGhShim writes a blocking `gh` script into existingBinDir (or creates a new temporary bin
// directory under tmpBase and prepends it to PATH when existingBinDir is empty). Any invocation of
// `gh` exits non-zero and reports that remote GitHub queries are disabled in the eval sandbox.
func InstallGhShim(env []string, existingBinDir, tmpBase string) (nextEnv []string, binDir string, remove func(), err error) {
	binDir = existingBinDir
	remove = func() {}
	nextEnv = env
	if binDir == "" {
		binDir, err = WorkDirFor(tmpBase, "bin")
		if err != nil {
			return nil, "", nil, err
		}
		remove = func() { RemoveWorkDir(binDir) }
		nextEnv = prependPath(env, binDir)
	}
	shim := filepath.Join(binDir, "gh")
	if err := os.WriteFile(shim, []byte(ghShimScript), 0o755); err != nil {
		remove()
		return nil, "", nil, err
	}
	if err := os.Chmod(shim, 0o755); err != nil {
		remove()
		return nil, "", nil, err
	}
	return nextEnv, binDir, remove, nil
}

func prependPath(env []string, dir string) []string {
	curPath, hasPath := envLookup(env, "PATH")
	if hasPath && curPath != "" {
		return setEnvVar(env, "PATH", dir+string(os.PathListSeparator)+curPath)
	}
	return setEnvVar(env, "PATH", dir)
}

var hostCredentialRelPaths = []string{
	".zshrc",
	".zshenv",
	".zprofile",
	".zlogin",
	".bashrc",
	".bash_profile",
	".profile",
	".netrc",
	".env",
	".aws",
	".kube",
	".docker",
	".gnupg",
	".ssh",
	".config/gh",
	".config/gcloud",
	".config/stripe",
	".supabase",
	".npmrc",
	".pypirc",
}

// BuildEvalDenyPaths collects host real home paths, host shell startup and credential paths,
// real repository checkouts (including main repo, sibling worktrees, registered home projects,
// and common project/workspace roots), and the eval output root, then deduplicates and excludes
// any path overlapping with AllowPaths.
func BuildEvalDenyPaths(o SandboxDenyOptions) []string {
	var candidates []string
	var realHomes []string
	addRealHome := func(dir string) {
		dir = strings.TrimSpace(dir)
		if dir == "" {
			return
		}
		realHomes = append(realHomes, dir)
		candidates = append(candidates, dir)
	}
	if v, ok := envLookup(o.HostEnv, HomeEnv); ok && strings.TrimSpace(v) != "" {
		addRealHome(v)
	}
	userHome := home.UserHome(envFuncOf(o.HostEnv))
	if userHome != "" {
		addRealHome(filepath.Join(userHome, "home"))
		for _, rel := range hostCredentialRelPaths {
			candidates = append(candidates, filepath.Join(userHome, filepath.FromSlash(rel)))
		}
		candidates = append(candidates,
			filepath.Join(userHome, "projects"),
			filepath.Join(userHome, "orca", "workspaces"),
		)
	}
	if o.HomeRepo != "" {
		addRealHome(o.HomeRepo)
	}

	appendRepoAndWorktrees := func(repo string) {
		repo = strings.TrimSpace(repo)
		if repo == "" {
			return
		}
		candidates = append(candidates, repo)
		if top := gitTopLevel(repo); top != "" {
			candidates = append(candidates, top)
		}
		candidates = append(candidates, gitWorktreePaths(repo)...)
	}
	for _, repo := range o.Repos {
		appendRepoAndWorktrees(repo)
	}
	seenHomes := map[string]bool{}
	for _, hDir := range realHomes {
		key := evalSymlinksOrClean(hDir)
		if seenHomes[key] {
			continue
		}
		seenHomes[key] = true
		b, err := os.ReadFile(filepath.Join(hDir, "AGENTS.md"))
		if err != nil {
			continue
		}
		for _, entry := range home.ParseProjects(string(b)) {
			if p := expandUserHome(entry.Path, userHome); p != "" {
				appendRepoAndWorktrees(p)
			}
		}
	}
	if o.OutRoot != "" {
		candidates = append(candidates, o.OutRoot)
	}

	allowed := normalizePathSet(o.AllowPaths)
	seen := make(map[string]bool, len(candidates))
	var out []string
	for _, raw := range candidates {
		p := strings.TrimSpace(raw)
		if p == "" {
			continue
		}
		abs, err := filepath.Abs(p)
		if err != nil {
			continue
		}
		norm := evalSymlinksOrClean(abs)
		if seen[norm] || pathOverlapsAny(norm, allowed) {
			continue
		}
		seen[norm] = true
		out = append(out, norm)
	}
	return out
}

func expandUserHome(p, userHome string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	if userHome != "" {
		if p == "~" {
			return userHome
		}
		if strings.HasPrefix(p, "~/") {
			return filepath.Join(userHome, filepath.FromSlash(p[2:]))
		}
	}
	return p
}

func gitWorktreePaths(repo string) []string {
	out, err := gitCmd(repo, "worktree", "list", "--porcelain")
	if err != nil {
		return nil
	}
	var paths []string
	for _, line := range strings.Split(string(out), "\n") {
		if p, ok := strings.CutPrefix(line, "worktree "); ok {
			if trimmed := strings.TrimSpace(p); trimmed != "" {
				paths = append(paths, trimmed)
			}
		}
	}
	return paths
}

func normalizePathSet(paths []string) []string {
	seen := make(map[string]bool, len(paths)*2)
	var out []string
	add := func(p string) {
		p = filepath.Clean(p)
		if p != "" && !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	for _, raw := range paths {
		p := strings.TrimSpace(raw)
		if p == "" {
			continue
		}
		abs, err := filepath.Abs(p)
		if err != nil {
			continue
		}
		add(abs)
		if resolved, err := filepath.EvalSymlinks(abs); err == nil {
			add(resolved)
		}
	}
	return out
}

func pathOverlapsAny(path string, allowed []string) bool {
	for _, a := range allowed {
		if isSameOrSubpath(path, a) || isSameOrSubpath(a, path) {
			return true
		}
	}
	return false
}

func isSameOrSubpath(parent, child string) bool {
	if parent == child {
		return true
	}
	sep := string(filepath.Separator)
	if parent == sep {
		return strings.HasPrefix(child, sep)
	}
	return strings.HasPrefix(child, parent+sep)
}
