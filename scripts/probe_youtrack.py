"""Read-only live check of the YouTrack adapter (OQ 55). Writes nothing.

    YT_TOKEN=perm:... python3 -I scripts/probe_youtrack.py https://bpf.youtrack.cloud AH-1 --field State

Reads one issue, the history of one enum field and the comments, through
the real adapter. Prints shapes and counts, never comment text or the token.
Use `--field State` before the Factory field exists: its history has the
same shape.
"""

from __future__ import annotations

import argparse
import os
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent.parent))

from factory.adapters.youtrack_tracker import YouTrackTracker  # noqa: E402
from factory.http import HttpClient  # noqa: E402


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("site")
    ap.add_argument("key")
    ap.add_argument("--field", default="Factory")
    args = ap.parse_args()
    token = os.environ.get("YT_TOKEN", "")
    if not token:
        print("set YT_TOKEN", file=sys.stderr)
        return 2
    client = HttpClient(args.site, token, github=False)
    me = client.get("/api/users/me", {"fields": "id,login"})
    print(f"token user: id={me.get('id')} login={me.get('login')}")
    tr = YouTrackTracker(client, args.field, me.get("id"))
    issue = tr.get_issue(args.key)
    print(f"issue {issue.ticket_key}: {args.field}={list(issue.labels)} open={issue.state.value} "
          f"reporter={issue.author.id} edits={issue.edit_count} last_edit={issue.last_edited_at}")
    events = tr.list_label_events(args.key)
    print(f"{len(events)} {args.field} events:")
    for e in events[-10:]:
        print(f"  {e.created_at:%Y-%m-%d %H:%M} {e.action.value:9} {e.label!r} by {e.actor.id}{' (token user)' if e.actor.id == me.get('id') else ''}")
    comments = tr.list_comments(args.key)
    print(f"{len(comments)} comments; edited: {sum(c.edited for c in comments)}; "
          f"authors: {sorted({c.author.id or '?' for c in comments})}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
