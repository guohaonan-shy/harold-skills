package seo

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// Env looks up an environment variable; OSEnv reads the real process environment.
type Env func(string) string

// OSEnv is os.Getenv as an Env.
var OSEnv Env = os.Getenv

const (
	// EnvHome overrides the seo-expert workspace directory (takes precedence over ~/.seo-expert/config.json).
	EnvHome = "SEO_EXPERT_HOME"
	// DefaultDirName is the default directory under the user's home directory.
	DefaultDirName = ".seo-expert"
	// ConfigFileName is the workspace configuration file inside ~/.seo-expert/.
	ConfigFileName = "config.json"
	// ProjectsFileName maps project names to code repositories inside <workspaceDir>/.
	ProjectsFileName = "seo-projects.json"
)

// WorkspaceConfig is ~/.seo-expert/config.json.
type WorkspaceConfig struct {
	WorkspaceDir string `json:"workspaceDir,omitempty"`
}

// ProjectEntry is one registered project in <workspaceDir>/seo-projects.json.
type ProjectEntry struct {
	Repo   string `json:"repo,omitempty"`
	Remote string `json:"remote,omitempty"`
}

// ProjectsFile is <workspaceDir>/seo-projects.json.
type ProjectsFile struct {
	Projects map[string]ProjectEntry `json:"projects"`
}

// WorkspaceResult is the resolved workspace and (when matched or named) project paths.
type WorkspaceResult struct {
	WorkspaceDir string `json:"workspaceDir"`
	Source       string `json:"source"` // "env" | "config" | "default"
	ConfigPath   string `json:"configPath"`
	ProjectsDir  string `json:"projectsDir"`
	Project      string `json:"project,omitempty"`
	ProjectDir   string `json:"projectDir,omitempty"`
	SeoMd        string `json:"seoMd,omitempty"`
	RecordsDir   string `json:"recordsDir,omitempty"`
	Repo         string `json:"repo,omitempty"`
}

// ProjectListItem is one entry printed by `dyna seo workspace list`.
type ProjectListItem struct {
	Name       string `json:"name"`
	ProjectDir string `json:"projectDir"`
	SeoMd      string `json:"seoMd"`
	HasSeoMd   bool   `json:"hasSeoMd"`
	RecordsDir string `json:"recordsDir"`
	Repo       string `json:"repo,omitempty"`
	Remote     string `json:"remote,omitempty"`
}

func envOrOS(e Env) Env {
	if e == nil {
		return OSEnv
	}
	return e
}

func userHome(e Env) (string, error) {
	if h := strings.TrimSpace(envOrOS(e)("HOME")); h != "" {
		return filepath.Clean(h), nil
	}
	h, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("找不到用户主目录：%v", err)
	}
	return filepath.Clean(h), nil
}

func expandHome(p, homeDir string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	if p == "~" {
		return homeDir
	}
	if strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		return filepath.Join(homeDir, p[2:])
	}
	return filepath.Clean(p)
}

// ResolveWorkspace resolves the seo-expert workspace directory without touching idea-loop's home:
// SEO_EXPERT_HOME > ~/.seo-expert/config.json (workspaceDir) > ~/.seo-expert.
func ResolveWorkspace(e Env) (WorkspaceResult, error) {
	e = envOrOS(e)
	homeDir, err := userHome(e)
	if err != nil {
		return WorkspaceResult{}, err
	}
	defaultDir := filepath.Join(homeDir, DefaultDirName)
	configPath := filepath.Join(defaultDir, ConfigFileName)

	res := WorkspaceResult{
		WorkspaceDir: defaultDir,
		Source:       "default",
		ConfigPath:   configPath,
	}

	if envDir := strings.TrimSpace(e(EnvHome)); envDir != "" {
		res.WorkspaceDir = expandHome(envDir, homeDir)
		res.Source = "env"
	} else if b, err := os.ReadFile(configPath); err == nil {
		var cfg WorkspaceConfig
		if err := json.Unmarshal(b, &cfg); err != nil {
			return WorkspaceResult{}, fmt.Errorf("读不懂 %s：%v", configPath, err)
		}
		if d := strings.TrimSpace(cfg.WorkspaceDir); d != "" {
			res.WorkspaceDir = expandHome(d, homeDir)
			res.Source = "config"
		}
	} else if !os.IsNotExist(err) {
		return WorkspaceResult{}, fmt.Errorf("读不到 %s：%v", configPath, err)
	}

	res.ProjectsDir = filepath.Join(res.WorkspaceDir, "projects")
	return res, nil
}

// SaveWorkspaceDir writes workspaceDir into ~/.seo-expert/config.json and returns the resolved workspace.
func SaveWorkspaceDir(dir string, e Env) (WorkspaceResult, error) {
	e = envOrOS(e)
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return WorkspaceResult{}, fmt.Errorf("工作目录不能为空")
	}
	homeDir, err := userHome(e)
	if err != nil {
		return WorkspaceResult{}, err
	}
	defaultDir := filepath.Join(homeDir, DefaultDirName)
	if err := os.MkdirAll(defaultDir, 0o755); err != nil {
		return WorkspaceResult{}, fmt.Errorf("建不了 %s：%v", defaultDir, err)
	}
	configPath := filepath.Join(defaultDir, ConfigFileName)
	cfg := WorkspaceConfig{WorkspaceDir: dir}
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return WorkspaceResult{}, err
	}
	b = append(b, '\n')
	if err := os.WriteFile(configPath, b, 0o644); err != nil {
		return WorkspaceResult{}, fmt.Errorf("写不了 %s：%v", configPath, err)
	}
	return ResolveWorkspace(e)
}

func readProjectsFile(workspaceDir string) (ProjectsFile, error) {
	pf := ProjectsFile{Projects: map[string]ProjectEntry{}}
	p := filepath.Join(workspaceDir, ProjectsFileName)
	b, err := os.ReadFile(p)
	if err != nil {
		if os.IsNotExist(err) {
			return pf, nil
		}
		return pf, fmt.Errorf("读不到 %s：%v", p, err)
	}
	if err := json.Unmarshal(b, &pf); err != nil {
		return pf, fmt.Errorf("读不懂 %s：%v", p, err)
	}
	if pf.Projects == nil {
		pf.Projects = map[string]ProjectEntry{}
	}
	return pf, nil
}

func writeProjectsFile(workspaceDir string, pf ProjectsFile) error {
	if err := os.MkdirAll(workspaceDir, 0o755); err != nil {
		return fmt.Errorf("建不了 %s：%v", workspaceDir, err)
	}
	p := filepath.Join(workspaceDir, ProjectsFileName)
	b, err := json.MarshalIndent(pf, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	if err := os.WriteFile(p, b, 0o644); err != nil {
		return fmt.Errorf("写不了 %s：%v", p, err)
	}
	return nil
}

// normalizeRemote turns SSH/HTTPS git remotes (e.g. git@github.com:o/r.git, https://github.com/o/r.git) into
// host/owner/repo (lowercased) so worktrees and different remote schemes match the same registered project.
func normalizeRemote(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	s = strings.TrimSuffix(s, ".git")
	s = strings.TrimSuffix(s, "/")
	for _, scheme := range []string{"https://", "http://", "ssh://"} {
		if strings.HasPrefix(s, scheme) {
			s = strings.TrimPrefix(s, scheme)
			if at := strings.Index(s, "@"); at >= 0 {
				if slash := strings.Index(s, "/"); slash < 0 || at < slash {
					s = s[at+1:]
				}
			}
			return strings.ToLower(s)
		}
	}
	// SCP-style: git@github.com:owner/repo
	if at := strings.Index(s, "@"); at >= 0 {
		s = s[at+1:]
	}
	if colon := strings.Index(s, ":"); colon >= 0 {
		s = s[:colon] + "/" + strings.TrimPrefix(s[colon+1:], "/")
	}
	return strings.ToLower(s)
}

func gitTopLevel(dir string) string {
	if dir == "" {
		return ""
	}
	cmd := exec.Command("git", "rev-parse", "--show-toplevel")
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func gitOriginRemote(dir string) string {
	if dir == "" {
		return ""
	}
	cmd := exec.Command("git", "remote", "get-url", "origin")
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return normalizeRemote(string(out))
}

func canonicalPath(p string) string {
	if p == "" {
		return ""
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return filepath.Clean(p)
	}
	if real, err := filepath.EvalSymlinks(abs); err == nil {
		return real
	}
	return abs
}

func sameOrUnder(child, parent string) bool {
	if child == "" || parent == "" {
		return false
	}
	c, p := canonicalPath(child), canonicalPath(parent)
	if c == p {
		return true
	}
	rel, err := filepath.Rel(p, c)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func resolveRecordsDir(projectDir, seoMdPath string) string {
	if seo, err := ReadSeoMd(seoMdPath); err == nil && seo.Site.RecordsDir != nil && *seo.Site.RecordsDir != "" {
		rd := strings.TrimSpace(*seo.Site.RecordsDir)
		if filepath.IsAbs(rd) {
			return filepath.Clean(rd)
		}
		return filepath.Join(projectDir, rd)
	}
	return filepath.Join(projectDir, DefaultRecordsDir)
}

func validateProjectName(name string) error {
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, `/\`) {
		return fmt.Errorf("项目名「%s」不合法", name)
	}
	return nil
}

// LocateProject resolves the workspace and locates a project either by explicit projectName or by matching cwd
// (repository path or origin remote) against <workspaceDir>/seo-projects.json.
func LocateProject(cwd, projectName string, e Env) (WorkspaceResult, error) {
	e = envOrOS(e)
	res, err := ResolveWorkspace(e)
	if err != nil {
		return WorkspaceResult{}, err
	}
	pf, err := readProjectsFile(res.WorkspaceDir)
	if err != nil {
		return WorkspaceResult{}, err
	}
	homeDir, _ := userHome(e)

	fill := func(name string, entry ProjectEntry) {
		res.Project = name
		res.ProjectDir = filepath.Join(res.ProjectsDir, name)
		res.SeoMd = filepath.Join(res.ProjectDir, "SEO.md")
		res.RecordsDir = resolveRecordsDir(res.ProjectDir, res.SeoMd)
		if entry.Repo != "" {
			res.Repo = expandHome(entry.Repo, homeDir)
		}
	}

	if projectName != "" {
		if err := validateProjectName(projectName); err != nil {
			return WorkspaceResult{}, err
		}
		fill(projectName, pf.Projects[projectName])
		return res, nil
	}

	if cwd == "" {
		return res, nil
	}

	// Stable iteration order when matching by path or remote.
	names := make([]string, 0, len(pf.Projects))
	for name := range pf.Projects {
		names = append(names, name)
	}
	sort.Strings(names)

	top := gitTopLevel(cwd)
	checkDir := cwd
	if top != "" {
		checkDir = top
	}

	// First pass: exact/ancestor repo path match.
	for _, name := range names {
		entry := pf.Projects[name]
		if entry.Repo == "" {
			continue
		}
		repoPath := expandHome(entry.Repo, homeDir)
		if sameOrUnder(checkDir, repoPath) || sameOrUnder(cwd, repoPath) {
			fill(name, entry)
			return res, nil
		}
	}

	// Second pass: normalized git origin remote match (handles worktrees of the same repo).
	if remote := gitOriginRemote(checkDir); remote != "" {
		for _, name := range names {
			entry := pf.Projects[name]
			if entry.Remote != "" && normalizeRemote(entry.Remote) == remote {
				fill(name, entry)
				return res, nil
			}
		}
	}

	return res, nil
}

// RegisterProject registers or updates a project in <workspaceDir>/seo-projects.json and ensures its project
// directory exists under <workspaceDir>/projects/<name>.
func RegisterProject(projectName, repo, remote string, e Env) (WorkspaceResult, error) {
	e = envOrOS(e)
	if err := validateProjectName(projectName); err != nil {
		return WorkspaceResult{}, err
	}
	ws, err := ResolveWorkspace(e)
	if err != nil {
		return WorkspaceResult{}, err
	}
	pf, err := readProjectsFile(ws.WorkspaceDir)
	if err != nil {
		return WorkspaceResult{}, err
	}
	homeDir, _ := userHome(e)
	entry := pf.Projects[projectName]
	if repo != "" {
		expanded := expandHome(repo, homeDir)
		if top := gitTopLevel(expanded); top != "" {
			expanded = top
		}
		entry.Repo = canonicalPath(expanded)
		if remote == "" {
			remote = gitOriginRemote(entry.Repo)
		}
	}
	if remote != "" {
		entry.Remote = normalizeRemote(remote)
	}
	pf.Projects[projectName] = entry
	if err := writeProjectsFile(ws.WorkspaceDir, pf); err != nil {
		return WorkspaceResult{}, err
	}
	if err := os.MkdirAll(filepath.Join(ws.ProjectsDir, projectName), 0o755); err != nil {
		return WorkspaceResult{}, fmt.Errorf("建不了项目目录：%v", err)
	}
	return LocateProject("", projectName, e)
}

// ListProjects returns every project registered in seo-projects.json or present under <workspaceDir>/projects/.
func ListProjects(e Env) ([]ProjectListItem, error) {
	e = envOrOS(e)
	ws, err := ResolveWorkspace(e)
	if err != nil {
		return nil, err
	}
	pf, err := readProjectsFile(ws.WorkspaceDir)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for name := range pf.Projects {
		seen[name] = true
	}
	if entries, err := os.ReadDir(ws.ProjectsDir); err == nil {
		for _, de := range entries {
			if de.IsDir() {
				seen[de.Name()] = true
			}
		}
	}
	names := make([]string, 0, len(seen))
	for name := range seen {
		names = append(names, name)
	}
	sort.Strings(names)
	homeDir, _ := userHome(e)
	out := make([]ProjectListItem, 0, len(names))
	for _, name := range names {
		pdir := filepath.Join(ws.ProjectsDir, name)
		seoMd := filepath.Join(pdir, "SEO.md")
		_, statErr := os.Stat(seoMd)
		entry := pf.Projects[name]
		repo := entry.Repo
		if repo != "" {
			repo = expandHome(repo, homeDir)
		}
		out = append(out, ProjectListItem{
			Name:       name,
			ProjectDir: pdir,
			SeoMd:      seoMd,
			HasSeoMd:   statErr == nil,
			RecordsDir: resolveRecordsDir(pdir, seoMd),
			Repo:       repo,
			Remote:     entry.Remote,
		})
	}
	return out, nil
}
