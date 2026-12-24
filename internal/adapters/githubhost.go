package adapters

// GitHub Git host adapter. Design 6.3, 6.7, 7.4. Branch heads, the base
// tarball, pull requests, reviews and the factory commit status. Push is not
// here: publish pushes with git.

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/httpclient"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/pycompat"
)

var branchShape = regexp.MustCompile(`^[A-Za-z0-9._-]+(?:/[A-Za-z0-9._-]+)*$`)

// Hosts a tarball download may be redirected to. Never sent the token.
var tarballHosts = []string{"codeload.github.com"}

// Limits of the host adapter.
const (
	StatusDescriptionMax = 140               // GitHub truncates or refuses longer ones
	DefaultTarballMax    = 200 * 1024 * 1024 // OQ 44: artifact limits per host are open
	DefaultStatusContext = "factory/check"
)

var commitStates = []string{"error", "failure", "pending", "success"}

func checkBranch(name string) error {
	if !branchShape.MatchString(name) || strings.Contains(name, "..") || strings.HasSuffix(name, ".lock") ||
		strings.HasPrefix(name, "-") || strings.Contains(name, "/.") || strings.HasPrefix(name, ".") {
		return ValueError("not a branch name the factory uses")
	}
	return nil
}

func checkSHA(value string) error {
	if !shaShape.MatchString(value) {
		return ValueError("a commit is a full 40-digit lower-case SHA")
	}
	return nil
}

// GitHubHost is the host adapter for one repository.
type GitHubHost struct {
	repository
	statusContext string // config git_host.status_context
}

// NewGitHubHost takes a repo as `owner/name`. maxPages 0 means the default.
func NewGitHubHost(client *httpclient.Client, repo, statusContext string, maxPages int) (*GitHubHost, error) {
	r, err := newRepository(client, repo, maxPages)
	if err != nil {
		return nil, err
	}
	if pycompat.Strip(statusContext) == "" {
		return nil, ValueError("status_context must be a non-empty string")
	}
	return &GitHubHost{r, statusContext}, nil
}

// FullName is `owner/name`.
func (h *GitHubHost) FullName() string { return h.owner + "/" + h.name }

// BranchHead is the commit a branch points at, or nil if there is no such
// branch. It uses git/ref, which matches the exact ref: the branches endpoint
// follows renamed branches, which would hide a rename.
func (h *GitHubHost) BranchHead(name string) (*BranchHead, error) {
	if err := checkBranch(name); err != nil {
		return nil, err
	}
	parts := strings.Split(name, "/")
	for i := range parts {
		parts[i] = pycompat.Quote(parts[i])
	}
	data, err := h.Client.Get(h.base()+"/git/ref/heads/"+strings.Join(parts, "/"), nil)
	if httpclient.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	s := &shape{}
	o := s.obj(data, "ref")
	if s.str(o, "ref", "ref") != "refs/heads/"+name {
		s.fail("ref names another branch")
	}
	target := s.obj(o.Value("object"), "ref.object")
	if s.str(target, "type", "ref.object") != "commit" {
		s.fail("ref does not point at a commit")
	}
	head := &BranchHead{name, s.sha(target, "sha", "ref.object")}
	if s.err != nil {
		return nil, s.err
	}
	return head, nil
}

// DefaultBranch is the repository's default branch.
func (h *GitHubHost) DefaultBranch() (string, error) {
	data, err := h.Client.Get(h.base(), nil)
	if err != nil {
		return "", err
	}
	s := &shape{}
	name := s.str(s.obj(data, "repository"), "default_branch", "repository")
	if s.err != nil {
		return "", s.err
	}
	return name, checkBranch(name)
}

// DefaultBranchHead is the head of the default branch.
func (h *GitHubHost) DefaultBranchHead() (*BranchHead, error) {
	name, err := h.DefaultBranch()
	if err != nil {
		return nil, err
	}
	head, err := h.BranchHead(name)
	if err == nil && head == nil {
		err = notFound("default branch %s has no head", name)
	}
	return head, err
}

// DownloadTarball writes the commit to dest as a tar file, gunzipped. GitHub
// redirects to codeload.github.com. The client follows only there and sends no
// token. Both sizes are capped at maxBytes. A failure removes dest.
func (h *GitHubHost) DownloadTarball(sha, dest string, maxBytes int64) (*Tarball, error) {
	if err := checkSHA(sha); err != nil {
		return nil, err
	}
	received, written, err := h.Client.Download(h.base()+"/tarball/"+sha, dest,
		httpclient.Download{MaxBytes: maxBytes, AllowedHosts: tarballHosts, Gunzip: true})
	if err != nil {
		return nil, err
	}
	file, err := os.Open(dest)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	digest := sha256.New()
	head := make([]byte, 512)
	n, err := io.ReadFull(file, head)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return nil, err
	}
	digest.Write(head[:n])
	if _, err := io.Copy(digest, file); err != nil {
		return nil, err
	}
	if n < 512 || string(head[257:262]) != "ustar" {
		if err := os.Remove(dest); err != nil {
			return nil, err
		}
		return nil, shapeError("the tarball is not a tar file")
	}
	return &Tarball{dest, sha, received, written, hex.EncodeToString(digest.Sum(nil))}, nil
}

// GetPull reads one pull request.
func (h *GitHubHost) GetPull(number int64) (*PullRequest, error) {
	if err := checkNumber(number); err != nil {
		return nil, err
	}
	data, err := h.Client.Get(fmt.Sprintf("%s/pulls/%d", h.base(), number), nil)
	if err != nil {
		return nil, err
	}
	return pull(data)
}

// ListPullsForHead lists open and closed PRs whose head is branch in this
// repo, oldest first.
func (h *GitHubHost) ListPullsForHead(branch string) ([]PullRequest, error) {
	if err := checkBranch(branch); err != nil {
		return nil, err
	}
	items, err := h.Client.Paginate(h.base()+"/pulls",
		object("head", h.owner+":"+branch, "state", "all", "sort", "created", "direction", "asc"), h.maxPages)
	if err != nil {
		return nil, err
	}
	out := []PullRequest{}
	for _, item := range items {
		pr, err := pull(item)
		if err != nil {
			return nil, err
		}
		// Defense in depth: keep only PRs from this repo's branch.
		if pr.HeadRef == branch && pr.HeadRepo != nil && sameRepo(*pr.HeadRepo, h.FullName()) {
			out = append(out, *pr)
		}
	}
	return out, nil
}

// sameRepo compares two repository names. GitHub names are ASCII; ToLower turns
// U+0130 into "i" and U+212A into "k", so a look-alike would match.
func sameRepo(found, wanted string) bool {
	return !strings.ContainsFunc(found, func(r rune) bool { return r > unicode.MaxASCII }) &&
		strings.ToLower(found) == strings.ToLower(wanted)
}

// ListReviews lists reviews in the order GitHub does (chronological).
func (h *GitHubHost) ListReviews(number int64) ([]Review, error) {
	if err := checkNumber(number); err != nil {
		return nil, err
	}
	items, err := h.Client.Paginate(fmt.Sprintf("%s/pulls/%d/reviews", h.base(), number), nil, h.maxPages)
	if err != nil {
		return nil, err
	}
	s := &shape{}
	out := []Review{}
	for _, item := range items {
		out = append(out, s.review(item))
	}
	if s.err != nil {
		return nil, s.err
	}
	return out, nil
}

// CreatePull opens a PR, ready for review (7.4). Never retried after a server error.
func (h *GitHubHost) CreatePull(title, body, head, base string) (*PullRequest, error) {
	if err := checkBranch(head); err != nil {
		return nil, err
	}
	if err := checkBranch(base); err != nil {
		return nil, err
	}
	if head == base {
		return nil, ValueError("head and base must differ")
	}
	if pycompat.Strip(title) == "" {
		return nil, ValueError("a PR needs a title and a body")
	}
	resp, err := h.Client.RequestJSON("POST", h.base()+"/pulls", httpclient.Call{Body: object(
		"title", title, "body", body, "head", head, "base", base, "draft", false, "maintainer_can_modify", false)})
	if err != nil {
		return nil, err
	}
	return pull(resp.Data)
}

// SetStatus sets the factory status on a commit, with the configured context.
func (h *GitHubHost) SetStatus(sha, state, description string, targetURL *string) (*CommitStatus, error) {
	if err := checkSHA(sha); err != nil {
		return nil, err
	}
	if !slices.Contains(commitStates, state) {
		return nil, ValueError(pycompat.Repr(state) + " is not a valid CommitState")
	}
	if utf8.RuneCountInString(description) > StatusDescriptionMax {
		return nil, ValueError(fmt.Sprintf("a status description has at most %d characters", StatusDescriptionMax))
	}
	body := object("state", state, "description", description, "context", h.statusContext)
	if targetURL != nil {
		u, err := url.Parse(*targetURL)
		if err != nil || u.Scheme != "https" {
			return nil, ValueError("target_url must be https")
		}
		body.Set("target_url", *targetURL)
	}
	// Setting the same status twice is harmless, so retries are safe.
	resp, err := h.Client.RequestJSON("POST", h.base()+"/statuses/"+sha,
		httpclient.Call{Body: body, Idempotent: httpclient.Idempotent()})
	if err != nil {
		return nil, err
	}
	s := &shape{}
	o := s.obj(resp.Data, "status")
	got := s.str(o, "state", "status")
	if !slices.Contains(commitStates, got) {
		s.fail("status.state is unknown")
	}
	out := &CommitStatus{
		ID:          s.integer(o, "id", "status"),
		State:       got,
		Context:     s.str(o, "context", "status"),
		Description: s.optStr(o, "description", "status"),
		TargetURL:   s.optStr(o, "target_url", "status"),
		Creator:     s.restActor(o.Value("creator"), "status.creator"),
	}
	if s.err != nil {
		return nil, s.err
	}
	return out, nil
}

// CommitPusher is who pushed sha to branch. Open question OQ 63: the guard
// binds approvals to the head commit in the bot's marker (7.3) until then.
func (h *GitHubHost) CommitPusher(branch, sha string) (*Actor, error) {
	return nil, errors.New("the pusher of a commit is open (OQ 63, spike S3 step 7)")
}

func pull(data any) (*PullRequest, error) {
	s := &shape{}
	o := s.obj(data, "pull request")
	head := s.obj(o.Value("head"), "pull.head")
	base := s.obj(o.Value("base"), "pull.base")
	headRepo := head.Value("repo")
	state := s.str(o, "state", "pull")
	if state != "open" && state != "closed" {
		s.fail("pull.state is unknown")
	}
	mergedAt := s.optTime(o, "merged_at", "pull")
	draft := false
	if v, ok := o.Get("draft"); ok {
		if draft, ok = v.(bool); !ok {
			s.fail("pull.draft is not a boolean")
		}
	}
	if o.Has("merged") && s.boolean(o, "merged", "pull") != (mergedAt != nil) {
		s.fail("pull.merged and pull.merged_at disagree")
	}
	out := &PullRequest{
		Number:         s.integer(o, "number", "pull"),
		Title:          s.str(o, "title", "pull"),
		State:          state,
		Merged:         mergedAt != nil,
		MergedAt:       mergedAt,
		MergeCommitSHA: s.optSHA(o, "merge_commit_sha", "pull"),
		Draft:          draft,
		HeadRef:        s.str(head, "ref", "pull.head"),
		HeadSHA:        s.sha(head, "sha", "pull.head"),
		BaseRef:        s.str(base, "ref", "pull.base"),
		BaseSHA:        s.sha(base, "sha", "pull.base"),
		Author:         s.restActor(o.Value("user"), "pull.user"),
		URL:            s.str(o, "html_url", "pull"),
	}
	if headRepo != nil {
		name := s.str(s.obj(headRepo, "pull.head.repo"), "full_name", "pull.head.repo")
		out.HeadRepo = &name
	}
	if s.err != nil {
		return nil, s.err
	}
	return out, nil
}

func (s *shape) review(data any) Review {
	o := s.obj(data, "review")
	state := s.str(o, "state", "review")
	if !slices.Contains([]string{"APPROVED", "CHANGES_REQUESTED", "COMMENTED", "DISMISSED", "PENDING"}, state) {
		s.fail("review.state is unknown")
	}
	return Review{
		ID:          s.integer(o, "id", "review"),
		NodeID:      s.str(o, "node_id", "review"),
		Author:      s.restActor(o.Value("user"), "review.user"),
		State:       state,
		CommitID:    s.optSHA(o, "commit_id", "review"),
		SubmittedAt: s.optTime(o, "submitted_at", "review"),
	}
}
