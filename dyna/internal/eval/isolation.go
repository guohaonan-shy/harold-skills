package eval

import (
	"fmt"
	"os"
	"os/exec"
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

// InstallGitOriginShim writes a `git` wrapper into existingBinDir (or creates a new temporary bin
// directory under tmpBase and prepends it to PATH when existingBinDir is empty). All commands are
// forwarded to the real git binary, except that `remote get-url` (without --push) prints origRemote
// when git resolves the URL to bareDir's file:// URL, keeping older `dyna` project lookup working
// while `.git/config`'s `url.<bare>.insteadOf` keeps fetches pinned to the frozen bare repo.
func InstallGitOriginShim(env []string, existingBinDir, tmpBase, bareDir, origRemote string) (nextEnv []string, binDir string, remove func(), err error) {
	if bareDir == "" || origRemote == "" {
		return env, existingBinDir, func() {}, nil
	}
	realGit, err := findRealGit(env, existingBinDir)
	if err != nil {
		return nil, "", nil, err
	}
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
	frozenURL := bareRepoURL(bareDir)
	script := fmt.Sprintf(`#!/bin/sh
REAL_GIT=%s
FROZEN_URL=%s
ORIG_REMOTE=%s

check_remote_get_url() {
  is_push=0
  seen_remote=0
  seen_get_url=0
  while [ "$#" -gt 0 ]; do
    arg="$1"
    shift
    if [ "$seen_remote" -eq 0 ]; then
      case "$arg" in
        --) return 1 ;;
        -C|-c|--git-dir|--work-tree|--namespace|--super-prefix|--config-env|--attr-source)
          [ "$#" -gt 0 ] && shift
          ;;
        -*)
          ;;
        remote)
          seen_remote=1
          ;;
        *)
          return 1
          ;;
      esac
    elif [ "$seen_get_url" -eq 0 ]; then
      case "$arg" in
        get-url) seen_get_url=1 ;;
        *) return 1 ;;
      esac
    else
      case "$arg" in
        --push|--push=true) is_push=1 ;;
      esac
    fi
  done
  [ "$seen_get_url" -eq 1 ] && [ "$is_push" -eq 0 ]
}

if check_remote_get_url "$@"; then
  out=$("$REAL_GIT" "$@")
  status=$?
  if [ "$status" -eq 0 ] && [ "$out" = "$FROZEN_URL" ]; then
    printf '%%s\n' "$ORIG_REMOTE"
    exit 0
  fi
  if [ -n "$out" ]; then
    printf '%%s\n' "$out"
  fi
  exit "$status"
fi

exec "$REAL_GIT" "$@"
`, shellQuote(realGit), shellQuote(frozenURL), shellQuote(origRemote))
	shim := filepath.Join(binDir, "git")
	if err := os.WriteFile(shim, []byte(script), 0o755); err != nil {
		remove()
		return nil, "", nil, err
	}
	if err := os.Chmod(shim, 0o755); err != nil {
		remove()
		return nil, "", nil, err
	}
	return nextEnv, binDir, remove, nil
}

func findRealGit(env []string, excludeDir string) (string, error) {
	excluded := ""
	if excludeDir != "" {
		excluded = evalSymlinksOrClean(excludeDir)
	}
	tryPath := func(pathVal string) string {
		for _, dir := range filepath.SplitList(pathVal) {
			if dir == "" {
				continue
			}
			if excluded != "" && evalSymlinksOrClean(dir) == excluded {
				continue
			}
			candidate := filepath.Join(dir, "git")
			if st, err := os.Stat(candidate); err == nil && !st.IsDir() && st.Mode()&0o111 != 0 {
				if abs, err := filepath.Abs(candidate); err == nil {
					return abs
				}
				return candidate
			}
		}
		return ""
	}
	if pathVal, ok := envLookup(env, "PATH"); ok {
		if found := tryPath(pathVal); found != "" {
			return found, nil
		}
	}
	if found := tryPath(os.Getenv("PATH")); found != "" {
		return found, nil
	}
	return exec.LookPath("git")
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// InstallShellPathShim writes shell startup files into a temporary directory under tmpBase so child
// shell sessions keep binDir at the front of PATH after startup initialization (for example macOS
// /etc/zprofile running path_helper). It sets ZDOTDIR (with .zshenv, .zprofile, and .zshrc) for zsh,
// sets BASH_ENV for non-login bash, and exports single-line bash functions for any staged gh, git,
// or dyna binaries present in binDir so login bash cannot bypass them via /etc/profile. The input
// env slice is not mutated, and the returned remove callback deletes the temporary directory.
func InstallShellPathShim(env []string, binDir, tmpBase string) (nextEnv []string, shellDir string, remove func(), err error) {
	if binDir == "" {
		return env, "", func() {}, nil
	}
	absBinDir := binDir
	if abs, absErr := filepath.Abs(binDir); absErr == nil {
		absBinDir = abs
	}
	shellDir, err = WorkDirFor(tmpBase, "shell")
	if err != nil {
		return nil, "", nil, err
	}
	cleanup := func() { RemoveWorkDir(shellDir) }
	pathInit := fmt.Sprintf(`_idea_loop_eval_bin=%s
case "${PATH-}:" in
  "$_idea_loop_eval_bin:"*) ;;
  *) PATH="$_idea_loop_eval_bin${PATH:+:$PATH}"; export PATH ;;
esac
unset _idea_loop_eval_bin
`, shellQuote(absBinDir))
	for _, name := range []string{".zshenv", ".zprofile", ".zshrc", "bash_env.sh"} {
		if err := os.WriteFile(filepath.Join(shellDir, name), []byte(pathInit), 0o644); err != nil {
			cleanup()
			return nil, "", nil, err
		}
	}
	nextEnv = setEnvVar(env, "ZDOTDIR", shellDir)
	nextEnv = setEnvVar(nextEnv, "BASH_ENV", filepath.Join(shellDir, "bash_env.sh"))
	for _, name := range []string{"gh", "git", "dyna"} {
		target := filepath.Join(absBinDir, name)
		if !isExecutableFile(target) {
			continue
		}
		var body string
		if name == "dyna" {
			body = fmt.Sprintf(`() { case "${PATH-}:" in %s*) %s "$@" ;; *) PATH=%s"${PATH:+:$PATH}" %s "$@" ;; esac; }`,
				shellQuote(absBinDir+string(os.PathListSeparator)),
				shellQuote(target),
				shellQuote(absBinDir),
				shellQuote(target))
		} else {
			body = fmt.Sprintf(`() { %s "$@"; }`, shellQuote(target))
		}
		nextEnv = setEnvVar(nextEnv, "BASH_FUNC_"+name+"%%", body)
	}
	return nextEnv, shellDir, cleanup, nil
}

func isExecutableFile(path string) bool {
	st, err := os.Stat(path)
	return err == nil && !st.IsDir() && st.Mode()&0o111 != 0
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
