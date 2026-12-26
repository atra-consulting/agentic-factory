# ADR-0046: A Copied Ticket Section Holds Only Safe Images

- **Status:** Accepted
- **Date:** 2026-12-25
- **Design source:** `docs/factory/02b-slice-runtime.md`, section 12.8 (rendered content); section 7.7
- **First slice:** yes
- **Approved by:** Karsten Silz, 2026-12-26

## Context

The intent step copies a ticket section word for word into a file that people view. A viewer loads a remote image at once. That tells the other server who reads and when, and the URL can carry data out.

The copy refuses remote images with one pattern, `REMOTE_IMAGE`. That pattern misses some forms. Tested on the Python program: brackets in the alt text, an escaped `]`, and an entity in the URL are all copied. See issue #82.

People also need images in a ticket, such as screenshots. Pasted screenshots live on `github.com`. The pattern refuses them today.

## Decision

A copied section may hold images in three exact forms. We refuse any other image.

1. `![alt](https://github.com/user-attachments/assets/<id>)`
2. `![alt](<path>)`, where the path is a plain relative path (`SAFE_RELATIVE`) and not empty.
3. `<img width="<n>" height="<n>" alt="alt" src="https://github.com/user-attachments/assets/<id>" />`. `width` and `height` are optional.

- `<id>` is a UUID: 8, 4, 4, 4 and 12 hex digits. Nothing follows it.
- `alt` holds no `[`, `]`, `\`, `<`, `>`, `"`, `&`, backtick, `$` or line break. The backtick and `$` were added while building: a code span or a math span binds before the brackets, so ``![a`](x) `](URL)`` is an image of `URL`.
- The attributes of form 3 keep this order, with one space between them.
- The check removes each exact match. The rest must hold no `![` and no HTML. So the check parses no URL.
- The reason stays `intent_bad_content`. `REMOTE_IMAGE` no longer applies to the copy.
- The other rules stay: other raw HTML, comments, link definitions, invisible characters and marker lines.
- It applies where a ticket section is copied. The checks on deliverables and on posted text do not change.
- Both programs change.

## Consequences

- Screenshots pasted into a GitHub ticket reach the intent file.
- This goes against section 12.8, which bans remote images and raw HTML. The exception covers GitHub attachments only. GitHub serves them, so no third party learns of the view.
- Images on any other host are refused. A person uploads them to the ticket instead.
- A relative path points from the folder of the intent file, not from the ticket.
- A literal `![` in code is refused unless it matches a form.
- Links stay allowed in the section. A link loads nothing until a person follows it.
- Rejected: any image from any host. It reopens the tracking and data risk.
- Rejected: a Markdown parser. It is a new dependency (ADR-0035).

Checked on GitHub on 2026-12-25, in this private repository:

- Pasting an image into the new-issue editor inserts form 3: `<img width="240" height="80" alt="image" src="https://github.com/user-attachments/assets/<id>" />`.
- A Markdown file on a branch shows the attachment, in form 1 and in form 3. GitHub serves it through a signed link.
- Without a login, the attachment URL answers 404.

Not checked: whether a second person with access sees an attachment from a submitted ticket. The check used one account and no submitted issue.

## Not Covered

Found while building. Each is older than this decision.

- HTML that has no `>` is copied when the section holds no image.
- A Mermaid fence can name an image or a style by URL. Whether a viewer loads it is not verified.

## Open Questions

- Should the copy also refuse links to other hosts, as deliverables do? Not part of this decision.
