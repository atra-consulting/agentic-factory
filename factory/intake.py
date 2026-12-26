"""Intake (7.7, 7.8): find a complete section in the ticket and copy it word for word.

The deterministic half of the intent check. A section counts only with
exactly one matching heading outside code blocks and HTML. It may hold no
raw HTML, HTML comment, link reference definition, image in another form (ADR-0046), invisible
character or marker-like line. The core writes the file; no agent does.
"""

from __future__ import annotations

import re

from factory import check, markers

FENCE = re.compile(r"^ {0,3}(`{3,}|~{3,})")
ATX = re.compile(r"^ {0,3}(#{1,6})[ \t]+(.*?)[ \t]*#*[ \t]*$")

# Reason IDs, posted in `assess` markers (8.8). Fixed text per ID in TEXT.
TEXT = {
    "no_intent_section": "The ticket has no section headed {heading}.",
    "two_intent_sections": "The ticket has more than one section headed {heading}.",
    "empty_intent": "The {heading} section is empty.",
    "intent_too_long": "The {heading} section is longer than {cap} characters.",
    "intent_bad_content": "The {heading} section holds HTML, a link definition, an image in another form, invisible "
                          "characters or a marker-like line.",
    "intent_dod_failed": "The intent fails a line of .factory/dod/intent.md.",
    "model_no_answer": "The intent review gave no clear answer.",
    "model_not_ready": "The intent review found the intent incomplete.",
}


def _lines_outside_code(body: str):
    """Yield (index, line, outside) for each line; `outside` is False inside fences and HTML blocks."""
    fence = None
    html = False
    for i, line in enumerate(body.split("\n")):
        m = FENCE.match(line)
        if fence:
            if m and m.group(1)[0] == fence[0] and len(m.group(1)) >= len(fence):
                fence = None
            yield i, line, False
            continue
        if m:
            fence = m.group(1)
            yield i, line, False
            continue
        if html:
            if not line.strip():
                html = False
            yield i, line, False
            continue
        if re.match(r"^ {0,3}<", line):
            html = True
            yield i, line, False
            continue
        yield i, line, True


# The only images a copied section may hold (ADR-0046). Exact forms, so no URL
# is ever parsed: a GitHub attachment or a plain relative path in Markdown, and
# the `<img>` tag GitHub writes for a pasted image.
# No backtick and no `$`: a code or math span binds before the brackets, so
# `![a`](x) `](URL)` would be an image of URL.
_ALT = r'[^\[\]\\<>"&`$\n]*'
_ID = r"[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}"
_ATTACHMENT = rf"https://github\.com/user-attachments/assets/{_ID}"
_PATH = r"[A-Za-z0-9._~#-][A-Za-z0-9._~/#-]*"  # no leading `/`
SAFE_IMAGE = re.compile(rf'!\[{_ALT}\]\((?:{_ATTACHMENT}|{_PATH})\)'
                        rf'|<img(?: width="[0-9]+")?(?: height="[0-9]+")? alt="{_ALT}" src="{_ATTACHMENT}" />')


def _bad_markup(section: str) -> bool:
    """HTML, a comment or an image that is not in one of the allowed forms."""
    rest, images = SAFE_IMAGE.subn("", section)
    # A removed tag may have held the `>` that made other text a tag. So next
    # to an image, no text may even open one.
    return bool(check.RAW_HTML.search(rest) or "<!--" in rest or "![" in rest
                or images and check.POSTED_TAG.search(rest))


def extract(body: str, heading: str, cap: int) -> tuple[str | None, str | None]:
    """(section, None) or (None, reason ID). CRLF becomes LF, as in the ticket hash (8.8)."""
    body = body.replace("\r\n", "\n").replace("\r", "\n")
    lines = body.split("\n")
    want = heading.strip().casefold()
    hits = [(i, len(m.group(1))) for i, line, outside in _lines_outside_code(body)
            if outside and (m := ATX.match(line)) and m.group(2).strip().casefold() == want]
    if not hits:
        return None, "no_intent_section"
    if len(hits) > 1:
        return None, "two_intent_sections"
    start, level = hits[0]
    end = len(lines)
    for i, line, outside in _lines_outside_code(body):
        if i > start and outside and (m := ATX.match(line)) and len(m.group(1)) <= level:
            end = i
            break
    section = "\n".join(lines[start + 1:end]).strip("\n")
    section = "\n".join(ln.rstrip() for ln in section.split("\n")).strip()
    if not section:
        return None, "empty_intent"
    if len(section) > cap:
        return None, "intent_too_long"
    if (_bad_markup(section) or re.search(r"\[[^\]]*\]:", section) or check._bad_chars(section) is not None
            or any(markers.starts_like_marker(ln) or ln.lstrip().startswith("[AI]") for ln in section.split("\n"))):
        return None, "intent_bad_content"
    return section, None


def reason_text(reason: str, heading: str, cap: int) -> str:
    return TEXT.get(reason, "The intent check did not pass.").format(heading=heading, cap=cap)
