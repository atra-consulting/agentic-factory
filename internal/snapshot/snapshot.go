// Package snapshot builds the guard's snapshot from the tracker, the host and
// the local mirror, as factory/snapshot.py. It reads only.
//
// Slice limits (4.4): approvers are `users:` lists. `group:` entries resolve by
// team membership, per account, bound to the account ID. `codeowners` lists
// individual `@login` owners from CODEOWNERS on the default branch; team owners
// and e-mail owners match nobody (fail closed, OQ 36).
package snapshot

import (
	"cmp"
	"fmt"
	"math/big"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/adapters"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/approvers"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/gitrepo"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/guard"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/pycompat"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/roles"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/strictjson"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/trackers"
)

const maxChain = 20

var codeownersPaths = []string{".github/CODEOWNERS", "CODEOWNERS", "docs/CODEOWNERS"}

var ownerRE = regexp.MustCompile(`\A@[A-Za-z0-9][A-Za-z0-9-]{0,38}\z`)

// BranchName is the factory branch of a ticket.
func BranchName(key string) string { return "factory/" + key }

// Teams is the part of the tracker that answers team questions.
type Teams interface {
	TeamMembership(org, team, login string, expectID *string) (*adapters.TeamMembership, error)
}

// Sources are the adapters and the mirror one snapshot reads from. Teams is
// nil for a tracker with no teams.
type Sources struct {
	Tracker trackers.Tracker
	Teams   Teams
	Host    *adapters.GitHubHost
	Repo    *gitrepo.Repo
}

// CodeownerLogins are the individual `@login` owners. Team (`@org/team`) and
// e-mail owners are left out.
func CodeownerLogins(text string) map[string]bool {
	out := map[string]bool{}
	for _, line := range pycompat.SplitLines(text) {
		line, _, _ = strings.Cut(line, "#")
		fields := pycompat.Fields(line)
		for i := 1; i < len(fields); i++ {
			if ownerRE.MatchString(fields[i]) {
				out[pycompat.Lower(fields[i][1:])] = true
			}
		}
	}
	return out
}

func groupNames(cfg *strictjson.Object) []string {
	tracker, gates := roles.Section(cfg, "tracker"), roles.Section(cfg, "gates")
	specs := []string{roles.Text(tracker, "gate1_actors"), roles.Text(tracker, "reporters"),
		roles.Text(gates, "intent_approvers"), roles.Text(gates, "spec_approvers"), roles.Text(gates, "plan_approvers")}
	for _, entry := range roles.Strings(tracker, "comment_authors") {
		if strings.HasPrefix(entry, "group:") {
			specs = append(specs, entry)
		}
	}
	var out []string
	for _, spec := range specs {
		if parsed, err := approvers.Parse(spec); err == nil && parsed.Group != "" {
			out = append(out, parsed.Group)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

type actor struct{ id, login string }

// members resolves groups and codeowners over the accounts seen on the ticket.
func members(cfg *strictjson.Object, src Sources, actors []actor, defaultHead string) (roles.Members, error) {
	out := roles.Members{}
	for _, group := range groupNames(cfg) {
		org, team, _ := strings.Cut(group, "/")
		yes := map[string]bool{}
		for _, a := range actors {
			if src.Teams == nil {
				return nil, fmt.Errorf("this tracker has no teams for group:%s", group)
			}
			m, err := src.Teams.TeamMembership(org, team, a.login, &a.id)
			if err != nil {
				return nil, err
			}
			if m.Answer == adapters.Yes {
				yes[a.id] = true
			}
		}
		out["group:"+group] = yes
	}
	// CODEOWNERS names GitHub logins. On another tracker the same login may be
	// someone else, so codeowners match nobody there (config refuses it too).
	tracker := roles.Section(cfg, "tracker")
	if slices.Contains(roles.Strings(tracker, "comment_authors"), "codeowners") && roles.Text(tracker, "type") == "github-issues" {
		owners := map[string]bool{}
		for _, path := range codeownersPaths {
			data, found, err := src.Repo.ReadFile(defaultHead, path)
			if err != nil {
				return nil, err
			}
			if found {
				text := string(data)
				if !utf8.ValidString(text) {
					text = strings.ToValidUTF8(text, "\ufffd")
				}
				owners = CodeownerLogins(text)
				break
			}
		}
		yes := map[string]bool{}
		for _, a := range actors {
			if owners[pycompat.Lower(a.login)] {
				yes[a.id] = true
			}
		}
		out["codeowners"] = yes
	}
	return out, nil
}

// chain reads the commits from the branch head back to the default branch
// (first parents).
func chain(src Sources, s *guard.Snapshot, head, defaultHead string) error {
	sha := head
	for range maxChain {
		if _, seen := s.Commits[sha]; sha == "" || seen {
			break
		}
		onDefault, err := src.Repo.IsAncestor(sha, defaultHead)
		if err != nil {
			return err
		}
		if onDefault {
			s.OnDefaultBranch[sha] = true
			break
		}
		c, err := src.Repo.Commit(sha)
		if err != nil {
			return err
		}
		s.Commits[sha] = c
		if len(c.Added) > 0 && len(c.Changed) == 0 {
			hash, ok, err := src.Repo.FilesHash(sha, c.Added)
			if err != nil {
				return err
			}
			if ok {
				s.FilesHashes[sha] = hash
			}
		}
		sha = ""
		if len(c.Parents) > 0 {
			sha = c.Parents[0]
		}
	}
	return nil
}

// seconds is int(datetime.timestamp()): it cuts toward zero.
func seconds(at time.Time) int64 {
	s := at.Unix()
	if s < 0 && at.Nanosecond() > 0 {
		s++
	}
	return s
}

func unix(at *time.Time) *int64 {
	if at == nil {
		return nil
	}
	t := seconds(*at)
	return &t
}

func id(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case int64:
		return strconv.FormatInt(t, 10)
	case *big.Int:
		return t.String()
	}
	return fmt.Sprint(v)
}

func text(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// Run names one guard run.
type Run struct {
	Key, ID, Ref             string
	Now                      int64
	PhaseHint, FrameworkHint string
}

// Build reads the snapshot.
func Build(cfg *strictjson.Object, run Run, src Sources) (*guard.Snapshot, error) {
	issue, err := src.Tracker.GetIssue(run.Key)
	if err != nil {
		return nil, err
	}
	events, err := src.Tracker.ListLabelEvents(run.Key)
	if err != nil {
		return nil, err
	}
	comments, err := src.Tracker.ListComments(run.Key)
	if err != nil {
		return nil, err
	}

	defaultHead, err := src.Host.DefaultBranchHead()
	if err != nil {
		return nil, err
	}
	branch := BranchName(run.Key)
	head, err := src.Host.BranchHead(branch)
	if err != nil {
		return nil, err
	}
	refspecs := []string{"+" + defaultHead.SHA + ":refs/factory/default"}
	s := &guard.Snapshot{Key: run.Key, RunID: run.ID, Ref: run.Ref, Now: run.Now, Config: cfg,
		Title: issue.Title, Body: issue.Body, Reporter: text(issue.Author.ID), IssueOpen: issue.State == "open",
		Labels: issue.Labels, BodyEditedAt: unix(issue.LastEditedAt), DefaultHead: defaultHead.SHA,
		Commits: map[string]guard.Commit{}, OnDefaultBranch: map[string]bool{}, FilesHashes: map[string]string{},
		PhaseHint: run.PhaseHint, FrameworkHint: run.FrameworkHint}
	if head != nil {
		s.BranchHead = head.SHA
		refspecs = append(refspecs, "+refs/heads/"+branch+":refs/remotes/origin/"+branch)
	}
	if err := src.Repo.Fetch(refspecs...); err != nil {
		return nil, err
	}
	if err := chain(src, s, s.BranchHead, defaultHead.SHA); err != nil {
		return nil, err
	}

	// In the order first seen; a later login of one account wins.
	var actors []actor
	at := map[string]int{}
	see := func(a adapters.Actor) {
		if a.ID == nil || a.Kind != adapters.User {
			return
		}
		if i, ok := at[*a.ID]; ok {
			actors[i].login = a.Login
			return
		}
		at[*a.ID] = len(actors)
		actors = append(actors, actor{*a.ID, a.Login})
	}
	for _, e := range events {
		see(e.Actor)
	}
	for _, c := range comments {
		see(c.Author)
	}
	if s.GroupMembers, err = members(cfg, src, actors, defaultHead.SHA); err != nil {
		return nil, err
	}

	pulls, err := src.Host.ListPullsForHead(branch)
	if err != nil {
		return nil, err
	}
	if len(pulls) > 0 {
		p := slices.MaxFunc(pulls, func(a, b adapters.PullRequest) int { return cmp.Compare(a.Number, b.Number) })
		s.PR = &guard.PullRequest{Number: p.Number, Open: p.State == "open", Merged: p.Merged}
	}

	for _, e := range events {
		s.LabelEvents = append(s.LabelEvents, guard.LabelEvent{ID: id(e.ID), Actor: text(e.Actor.ID),
			ActorIsBot: e.Actor.Kind == adapters.Bot, Label: e.Label, Added: e.Action == adapters.Labeled,
			At: seconds(e.CreatedAt)})
	}
	for _, c := range comments {
		edited := unix(c.LastEditedAt)
		// As Python's `or`: a time of 0 counts as none.
		if (edited == nil || *edited == 0) && c.Edited() {
			edited = unix(&c.UpdatedAt)
		}
		s.Comments = append(s.Comments, guard.Comment{ID: id(c.ID), Author: text(c.Author.ID),
			AuthorIsBot: c.Author.Kind == adapters.Bot, Body: c.Body, At: seconds(c.CreatedAt), Edited: c.Edited(),
			EditedAt: edited})
	}
	return s, nil
}

// AuthorsDoc is `in/authors.json` for fetch.
func AuthorsDoc(m roles.Members) *strictjson.Object {
	names := make([]string, 0, len(m))
	for name := range m {
		names = append(names, name)
	}
	slices.Sort(names)
	out := strictjson.NewObject()
	for _, name := range names {
		ids := []string{}
		for v := range m[name] {
			ids = append(ids, v)
		}
		slices.SortFunc(ids, func(a, b string) int {
			return cmp.Or(cmp.Compare(utf8.RuneCountInString(a), utf8.RuneCountInString(b)), strings.Compare(a, b))
		})
		list := []any{}
		for _, v := range ids {
			list = append(list, v)
		}
		out.Set(name, list)
	}
	doc := strictjson.NewObject()
	doc.Set("version", big.NewInt(1))
	doc.Set("members", out)
	return doc
}
