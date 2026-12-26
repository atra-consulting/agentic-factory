# ADR-0044: The Proxy Forwards Only Inline Sources

- **Status:** Proposed
- **Date:** 2026-12-25
- **Design source:** `docs/factory/02b-slice-runtime.md`, section 12.5
- **First slice:** yes
- **Approved by:** Karsten Silz, 2026-12-26

## Context

The model proxy is the only way out of a closed agent job (12.5). It checks the `type` of each content block, but not where an `image` or `document` block gets its content. A `url` source makes the model API fetch an address that code in the container chose. That address can carry private data. A `file` source reads stored files, which 12.5 names as a risk. See issue #80.

## Decision

We forward a block's content only when it is in the request itself.

- An `image` block needs a `source` object with `type` `base64`.
- A `document` block needs a `source` object with `type` `base64`, `text` or `content`.
- A `base64` or `text` source holds `type`, `media_type` and `data` only. All are strings.
- A `content` source holds `type` and `content` only. `content` is a string or a list of `text` and `image` blocks. The same rules apply to them.
- The rules apply at every depth, `tool_result` included, and in `system`.
- We refuse everything else with status 403: `url`, `file`, unknown types, extra keys and a missing `source`.
- Both programs change, with the same status and message.

## Consequences

- The model API gets no address to fetch through these blocks.
- The harness cannot send an image or a PDF by URL or file ID. Claude Code sends base64 for files it reads (checked below).
- A new source type in the model API is refused until we add it.
- This does not close the model endpoint as a channel. Other fields stay, such as `anthropic-beta`.
- Rejected: a list of allowed URL hosts. The path and query would still carry data.

## Check of Claude Code

Checked on 2026-12-26 with Claude Code 2.1.348, 2.1.356 and 2.1.358 and the adapter's main flags, against a local fake model server.

- The files: a small and a large PNG, a short PDF, three pages of a long PDF, a notebook with an image, and a text file.
- Every `image` and `document` block had a `base64` source with `type`, `media_type` and `data` only. The blocks had the keys `type` and `source` only.
- All requests went to `/v1/messages`. None used the files API.
- An image URL in the prompt did not become a block.

Not checked: the tested version 2.1.353 itself. It lies between the checked versions.

## Open Questions

- Should `anthropic-beta` also be limited to the names the harness needs? The automated review suggested it. The check above saw six or seven names, which differ by version. It is not part of this decision.
- Should the other keys of each block type be limited too? Not part of this decision.
