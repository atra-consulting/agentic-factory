// Package trackers picks the tracker adapter and says how a ticket key reads
// on it, as factory/trackers.py. Design 6.2.
//
// GitHub Issues keys are issue numbers (123). YouTrack keys carry the project
// (AH-12). Each key passes its tracker's fixed shape and the config's
// key_pattern before any use: branch names come from it (12.8).
package trackers

import (
	"math/big"
	"regexp"
	"strconv"
	"strings"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/adapters"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/httpclient"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/pattern"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/pycompat"
	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/strictjson"
)

var keyShape = map[string]*regexp.Regexp{
	"github-issues": regexp.MustCompile(`^[1-9][0-9]{0,9}$`),
	"youtrack":      regexp.MustCompile(`^[A-Z][A-Z0-9_]{0,19}-[1-9][0-9]{0,9}$`),
}

var built = []string{"github-issues", "youtrack"}

// DefaultStateField is the YouTrack field the factory owns.
const DefaultStateField = "Factory"

// Exit codes of design 11.4 that this package ends with.
const (
	ExitCrash         = 1
	ExitRefused       = 2
	ExitConfigInvalid = 4
)

// ExitError ends a command with a code and a message.
type ExitError struct {
	Code    int
	Message string
}

func (e *ExitError) Error() string { return e.Message }

func section(cfg *strictjson.Object, key string) *strictjson.Object {
	o, _ := cfg.Value(key).(*strictjson.Object)
	return o
}

func text(o *strictjson.Object, key string) string {
	s, _ := o.Value(key).(string)
	return s
}

// RequireBuilt returns the config's tracker type if there is an adapter for it.
func RequireBuilt(cfg *strictjson.Object) (string, error) {
	kind := text(section(cfg, "tracker"), "type")
	if _, ok := keyShape[kind]; !ok {
		return "", &ExitError{ExitConfigInvalid,
			"tracker type " + kind + " is not built yet (" + strings.Join(built, ", ") + " are)"}
	}
	return kind, nil
}

// KeyOK says whether key has the tracker's shape and matches key_pattern.
func KeyOK(cfg *strictjson.Object, key string) bool {
	shape := keyShape[text(section(cfg, "tracker"), "type")]
	if shape == nil || !shape.MatchString(key) {
		return false
	}
	rx, _ := pattern.Compile(text(cfg, "key_pattern"), false)
	return rx != nil && rx.FullMatch(key)
}

// CheckKey refuses a key the config does not allow.
func CheckKey(cfg *strictjson.Object, key string) (string, error) {
	if _, err := RequireBuilt(cfg); err != nil {
		return "", err
	}
	if !KeyOK(cfg, key) {
		return "", &ExitError{ExitRefused, "key " + pycompat.Repr(key) + " does not match key_pattern"}
	}
	return key, nil
}

// Tracker is what a job needs from a tracker. Keys are checked ticket keys.
type Tracker interface {
	GetIssue(key string) (*adapters.Issue, error)
	ListComments(key string) ([]adapters.Comment, error)
	ListLabelEvents(key string) ([]adapters.LabelEvent, error)
	TeamMembership(org, team, login string, expectID *string) (*adapters.TeamMembership, error)
	UserPermission(login string, expectID *string) (*adapters.RepoPermission, error)
	AddLabel(key, label string) ([]string, error)
	RemoveLabel(key, label string) ([]string, error)
	AddComment(key, body string) (*adapters.Comment, error)
}

// github takes a key where the adapter takes an issue number.
type github struct{ *adapters.GitHubTracker }

// number is 0 for a key that is no number; the adapter refuses 0.
func number(key string) int64 {
	n, err := strconv.ParseInt(key, 10, 64)
	if err != nil {
		return 0
	}
	return n
}

func (g github) GetIssue(key string) (*adapters.Issue, error) {
	return g.GitHubTracker.GetIssue(number(key))
}

func (g github) ListComments(key string) ([]adapters.Comment, error) {
	return g.GitHubTracker.ListComments(number(key))
}

func (g github) ListLabelEvents(key string) ([]adapters.LabelEvent, error) {
	return g.GitHubTracker.ListLabelEvents(number(key))
}

func (g github) AddLabel(key, label string) ([]string, error) {
	return g.GitHubTracker.AddLabel(number(key), label)
}

func (g github) RemoveLabel(key, label string) ([]string, error) {
	return g.GitHubTracker.RemoveLabel(number(key), label)
}

func (g github) AddComment(key, body string) (*adapters.Comment, error) {
	return g.GitHubTracker.AddComment(number(key), body)
}

// Make builds the adapter and returns its client too. API URLs come from the
// fixed GitHub URL or the reviewed config, never from a runner variable:
// nothing can redirect the token (12.4). A nil transport means the real one.
func Make(cfg *strictjson.Object, token string, transport httpclient.Transport,
	log func(string)) (Tracker, *httpclient.Client, error) {
	kind, err := RequireBuilt(cfg)
	if err != nil {
		return nil, nil, err
	}
	if token == "" {
		return nil, nil, &ExitError{ExitCrash, "FACTORY_TRACKER_TOKEN must be set"}
	}
	t := section(cfg, "tracker")
	if kind == "github-issues" {
		client, err := httpclient.New("https://api.github.com", token, transport, httpclient.Options{Log: log})
		if err != nil {
			return nil, nil, err
		}
		tracker, err := adapters.NewGitHubTracker(client, text(t, "repo"), 0)
		if err != nil {
			return nil, nil, err
		}
		return github{tracker}, client, nil
	}
	client, err := httpclient.New(text(t, "site"), token, transport, httpclient.Options{Log: log, Plain: true})
	if err != nil {
		return nil, nil, err
	}
	bot := ""
	switch v := t.Value("bot_account_id").(type) {
	case string:
		bot = v
	case *big.Int:
		bot = v.String()
	}
	field := text(t, "state_field")
	if field == "" {
		field = DefaultStateField
	}
	tracker, err := adapters.NewYouTrackTracker(client, field, bot, 0)
	if err != nil {
		return nil, nil, err
	}
	return tracker, client, nil
}
