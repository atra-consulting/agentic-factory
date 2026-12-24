// Package adapters holds the tracker and host adapters, as factory/adapters.
// Design 6.2, 6.3.
//
// Adapters translate. They never decide whether a gate passed. So these types
// carry what the API said, plus a few plain methods such as Edited. Account IDs
// are strings, as in the config, so the guard compares like with like.
package adapters

import "time"

// ActorKind is the kind of an account.
type ActorKind string

// The kinds. Ghost is a deleted account; Other is a type this code does not know.
const (
	User         ActorKind = "User"
	Bot          ActorKind = "Bot"
	Organization ActorKind = "Organization"
	Mannequin    ActorKind = "Mannequin"
	Ghost        ActorKind = "Ghost"
	Other        ActorKind = "Other"
)

// Actor is an account. ID is nil for a ghost. Logins differ between REST and
// GraphQL: compare IDs, never logins.
type Actor struct {
	ID    *string   `json:"id"`
	Login string    `json:"login"`
	Kind  ActorKind `json:"kind"`
}

// IsPerson says whether the account is a person.
func (a Actor) IsPerson() bool { return a.Kind == User && a.ID != nil }

// Issue is a ticket.
type Issue struct {
	Number       int64      `json:"number"`
	NodeID       string     `json:"node_id"`
	Title        string     `json:"title"`
	Body         string     `json:"body"`   // raw Markdown, exactly as served
	Labels       []string   `json:"labels"` // names as served, in served order
	State        string     `json:"state"`  // open or closed
	Author       Actor      `json:"author"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
	LastEditedAt *time.Time `json:"last_edited_at"` // body or title; nil: never edited
	EditCount    int64      `json:"edit_count"`
	Key          *string    `json:"key"` // where the key is not the number (YouTrack AH-12)
}

// Comment is one comment. ID is an int64 on GitHub and a string on YouTrack.
type Comment struct {
	ID           any        `json:"id"`
	NodeID       string     `json:"node_id"`
	Author       Actor      `json:"author"`
	Body         string     `json:"body"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
	LastEditedAt *time.Time `json:"last_edited_at"` // nil in REST results
}

// Edited fails closed: either signal counts as an edit.
func (c Comment) Edited() bool { return c.LastEditedAt != nil || !c.UpdatedAt.Equal(c.CreatedAt) }

// Label actions.
const (
	Labeled   = "labeled"
	Unlabeled = "unlabeled"
)

// LabelEvent is a label added or removed. ID is an int64 on GitHub and a
// string on YouTrack.
type LabelEvent struct {
	ID        any       `json:"id"`
	NodeID    string    `json:"node_id"`
	Action    string    `json:"action"`
	Label     string    `json:"label"`
	Actor     Actor     `json:"actor"`
	CreatedAt time.Time `json:"created_at"`
	ViaApp    *string   `json:"via_app"`
}

// Answer is yes, no, or cannot tell: the token may not see it, or it is unclear.
type Answer string

// The answers.
const (
	Yes        Answer = "yes"
	No         Answer = "no"
	CannotTell Answer = "cannot_tell"
)

// TeamMembership says YES only for an active membership.
type TeamMembership struct {
	Org    string  `json:"org"`
	Team   string  `json:"team"`
	Login  string  `json:"login"`
	Answer Answer  `json:"answer"`
	State  *string `json:"state"`
	Detail string  `json:"detail"`
}

// RepoPermission is what an account may do on the repository.
type RepoPermission struct {
	Login         string  `json:"login"`
	UserID        *string `json:"user_id"`
	Role          *string `json:"role"`       // role_name; may be a custom role
	Permission    *string `json:"permission"` // legacy: admin, write, read or none
	AtLeastTriage Answer  `json:"at_least_triage"`
	Detail        string  `json:"detail"`
}

// BranchHead is the commit a branch points at.
type BranchHead struct {
	Name string `json:"name"`
	SHA  string `json:"sha"`
}

// PullRequest is one pull request.
type PullRequest struct {
	Number         int64      `json:"number"`
	Title          string     `json:"title"`
	State          string     `json:"state"` // open or closed
	Merged         bool       `json:"merged"`
	MergedAt       *time.Time `json:"merged_at"`
	MergeCommitSHA *string    `json:"merge_commit_sha"`
	Draft          bool       `json:"draft"`
	HeadRef        string     `json:"head_ref"`
	HeadSHA        string     `json:"head_sha"`
	HeadRepo       *string    `json:"head_repo"` // nil when the fork was deleted
	BaseRef        string     `json:"base_ref"`
	BaseSHA        string     `json:"base_sha"`
	Author         Actor      `json:"author"`
	URL            string     `json:"url"`
}

// Review is one pull request review.
type Review struct {
	ID          int64      `json:"id"`
	NodeID      string     `json:"node_id"`
	Author      Actor      `json:"author"`
	State       string     `json:"state"`
	CommitID    *string    `json:"commit_id"`
	SubmittedAt *time.Time `json:"submitted_at"`
}

// CommitStatus is a status on a commit.
type CommitStatus struct {
	ID          int64   `json:"id"`
	State       string  `json:"state"`
	Context     string  `json:"context"`
	Description *string `json:"description"`
	TargetURL   *string `json:"target_url"`
	Creator     Actor   `json:"creator"`
}

// Tarball is a downloaded commit.
type Tarball struct {
	Path          string `json:"path"`
	SHA           string `json:"sha"`            // the commit asked for
	ReceivedBytes int64  `json:"received_bytes"` // gzip bytes from the server
	TarBytes      int64  `json:"tar_bytes"`      // bytes written, after gunzip
	SHA256        string `json:"sha256"`         // of the written tar
}
