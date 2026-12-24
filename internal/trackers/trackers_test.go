package trackers

import (
	"errors"
	"testing"

	"github.com/atra-consulting/ksilz-atra-agent-factory/internal/strictjson"
)

func config(t *testing.T, text string) *strictjson.Object {
	t.Helper()
	v, err := strictjson.Parse(text)
	if err != nil {
		t.Fatal(err)
	}
	return v.(*strictjson.Object)
}

func TestKeysAndMake(t *testing.T) {
	cfg := config(t, `{"key_pattern": "^AH-[0-9]+$", "tracker": {"type": "youtrack", "site": "https://yt.example"}}`)
	for key, ok := range map[string]bool{"AH-12": true, "XY-12": false, "12": false, "AH-12\n": false, "ah-12": false} {
		if KeyOK(cfg, key) != ok {
			t.Errorf("KeyOK(%q) = %v", key, !ok)
		}
	}
	var exit *ExitError
	if _, err := CheckKey(cfg, "XY-1"); !errors.As(err, &exit) || exit.Code != ExitRefused {
		t.Error(err)
	}
	if _, client, err := Make(cfg, "t0ken", nil, nil); err != nil || client.BaseURL != "https://yt.example" || client.GitHub {
		t.Error(client, err)
	}
	if _, _, err := Make(cfg, "", nil, nil); !errors.As(err, &exit) || exit.Code != ExitCrash {
		t.Error(err)
	}
	jira := config(t, `{"tracker": {"type": "jira-cloud"}}`)
	if _, _, err := Make(jira, "t", nil, nil); !errors.As(err, &exit) || exit.Code != ExitConfigInvalid {
		t.Error(err)
	}
}
