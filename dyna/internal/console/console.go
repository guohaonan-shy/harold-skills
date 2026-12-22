// Package console is session management done through one control console: the program a person watches sessions
// in (workspaces, chats, a board of groups). Skills and runtime descriptions call `dyna session …`; which console
// does the work follows the runtime (see package session), and each console's own commands live only in its
// implementation here.
//
// One implementation per console; a console with none is not driven by dyna.
package console

import (
	"io"
	"time"
)

// Groups are the names the workflows put sessions under, in board order.
var Groups = []string{"triage", "in-design", "todo", "in-progress", "in-review", "blocked", "done"}

// IsGroup is whether name is one of Groups.
func IsGroup(name string) bool {
	for _, g := range Groups {
		if g == name {
			return true
		}
	}
	return false
}

// CLIs are, per implemented console (named like the runtime it serves), the console's own command-line program.
// A runtime description's 「会话管理」 must not call these: the commands are written here, once.
var CLIs = map[string]string{"orca": "orca"}

// OpenOptions is a new workspace, and optionally a chat in it with a first prompt.
type OpenOptions struct {
	// Repo is the main checkout the workspace is a worktree of.
	Repo string
	// Name is the workspace's (and its directory's) name.
	Name string
	// Branch is the branch the workspace stands on; empty lets the console pick.
	Branch string
	// Base is the ref a new branch starts from; empty is the repository's default.
	Base string
	// Title and Group place it on the board; empty leaves the console's own.
	Title, Group string
	// Issue is the issue to link: a GitHub number, or a Linear key (FA-123) or URL; empty for none.
	Issue string
	// Prompt, when not empty, opens a chat in the workspace and sends it; Agent/Model/Effort pick who runs the chat
	// (empty is the console's default).
	Prompt, Agent, Model, Effort string
}

// ChatOptions opens a chat in an existing workspace and sends a first prompt.
type ChatOptions struct {
	Workspace string
	Agent     string
	Model     string
	Effort    string
	Prompt    string
	Focus     bool
}

// Workspace is one workspace on the board.
type Workspace struct {
	Path   string `json:"path"`
	Branch string `json:"branch"`
	Title  string `json:"title"`
	// Group is the workflow's name for the board column it is in; empty when the column is not one of Groups.
	Group string `json:"group"`
	// Status is the console's own id for that column.
	Status string `json:"status"`
	// Issue is the issue the workspace is linked to (a GitHub number or a Linear key), empty for none.
	Issue    string    `json:"issue,omitempty"`
	Sessions []Session `json:"sessions,omitempty"`
}

// Session is one chat (or agent) in a workspace.
type Session struct {
	ID    string `json:"id"`
	Kind  string `json:"kind,omitempty"`
	Agent string `json:"agent,omitempty"`
	// State is the console's word for where the session is: working, waiting, blocked, done.
	State string `json:"state,omitempty"`
	Title string `json:"title,omitempty"`
}

// Opened is what Open made.
type Opened struct {
	Reused    bool      `json:"reused,omitempty"`
	Workspace Workspace `json:"workspace"`
	// Session is the chat it opened, nil when no prompt was given.
	Session *Session `json:"session"`
}

// Sent is a message a session took; Request is what Wait waits on.
type Sent struct {
	Session string `json:"session"`
	Request string `json:"request"`
}

// Waited is how a wait for the turn that took a message ended.
type Waited struct {
	Request string `json:"request"`
	// Status is done (the turn ended), timed_out (the limit ran out first), or the console's word for why it cannot
	// tell.
	Status string `json:"status"`
	// Outcome is how a done turn ended (success when it answered).
	Outcome string `json:"outcome,omitempty"`
	// Rounds is how many single waits it took; Waited is the seconds it took in all.
	Rounds int `json:"rounds"`
	Waited int `json:"waited"`
}

// Entry is one entry of a conversation.
type Entry struct {
	Kind string `json:"kind"`
	Role string `json:"role,omitempty"`
	Text string `json:"text"`
}

// Transcript is a session's conversation, newest last.
type Transcript struct {
	Session string  `json:"session"`
	State   string  `json:"state"`
	Entries []Entry `json:"entries"`
}

// Console is what a control console does for session management.
type Console interface {
	// Open makes a workspace (and a chat in it when o.Prompt is set) and puts it under its title and group.
	Open(o OpenOptions) (Opened, error)
	// Chat opens a chat in an existing workspace and sends prompt; Focus brings the new chat into view.
	Chat(o ChatOptions) (Session, error)
	// Send gives a session a message.
	Send(session, text string) (Sent, error)
	// Wait waits for the turn that took a message to end, at most limit in all.
	Wait(request string, limit time.Duration) (Waited, error)
	// Read is a session's newest entries ("self" is the calling session).
	Read(session string, limit int) (Transcript, error)
	// List is the workspaces not archived, with their sessions; group narrows it, limit caps it (0 is no cap).
	List(group string, limit int) ([]Workspace, error)
	// Set moves a workspace to group and retitles it; an empty one is left as it is.
	Set(workspace, group, title string) (Workspace, error)
	// Close removes a workspace (worktree, branch, processes inside); endSelf also ends the calling session after.
	Close(out io.Writer, workspace, repo string, force, endSelf bool) error
}
