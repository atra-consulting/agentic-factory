# Extension: Spec Kit and BMad

Part of the atra Agentic Factory design. Start at the [index](00-index.md).

Not part of the first slice. Design only. Section numbers match the slice files ([02a-slice-lifecycle.md](02a-slice-lifecycle.md) and [02b-slice-runtime.md](02b-slice-runtime.md)).

**Waits on:** OpenSpec runs in the slice. Then fill in the Spec Kit and BMad values from a real run (OQ 41, 43, 56, 58). The cost numbers in 10.4 come from one lab run each.

### 10.1 (Spec Kit and BMad rows): Runtime Needs

| Framework | License | Runtime | Install | Unattended init | Artifacts |
|---|---|---|---|---|---|
| Spec Kit | MIT [S-0001] | Python 3.11+ and `uv` [S-0001]. S-0008 recommends `uv` and also allows `pipx`. | `uv tool install specify-cli` [S-0001, S-0007] | `specify init --here --force --non-interactive --integration claude` [S-0008]. Writes scripts under `.specify/scripts/` [S-0008]. Git optional [S-0008]. | Spec folder; `bug` extension writes `.specify/bugs/` [S-0001] |
| BMad Method | MIT [S-0034] | Node 20.12+, Python 3.10+, `uv` [S-0034, S-0040] | `npx bmad-method install` [S-0034, S-0043] | Not in records | Internal: PRD under `_bmad-output/planning-artifacts/`, spec under `_bmad-output/specs/` |

### 10.3 (Spec Kit and BMad columns): Per-Framework Config Block

| Field | Spec Kit | BMad |
| --- | --- | --- |
| `spec_change_re` | open (OQ 41) | open (OQ 43) |
| `doc_paths` | open (OQ 41) | `^_bmad-output/` (internal) |
| `spec_files`, `plan_files` | open (OQ 41) | open (OQ 43) |
| `spec_required`, `plan_required` | open | open |
| `spec_main` | open | open (OQ 56) |
| `intent_skill`, `spec_skill`, `plan_skill`, `test_skill` | spec: `/speckit-specify`; plan: `/speckit-plan` [S-0008]; others open | open (OQ 56) |
| `intent_file`, `test_file` | `intent.md`, `test.md` | `intent.md`, `test.md` |
| `spec_prompts`, `plan_prompts`, `build_prompts`, `revise_prompt` | open | open |
| `plan_tools`, `build_tools` | open | open (OQ 43) |
| `build_writable_spec` | task check-offs | open |
| `env`, `forbidden_env` | `SPECKIT_COPILOT_ALLOW_ALL_TOOLS` exactly `0` | open |
| `install` | see 10.1 | see 10.1 |

### 10.4 Cost Per Framework (Internal)

Internal. Not quote-checked. Source: the Lekkerland workshop lab (`02-agent-factory/einrichtung/factory/README.md`).

- Same small demo ticket per framework. One run each.
- Copilot CLI 1.0.115, model `claude-sonnet-5.5`.
- Cost in Copilot AI Credits. The workshop notes say 1 credit = 0.01 USD.
- All three frameworks are free (MIT, 10.1). Credits are the only cost.

| Framework | Spec | Build 1 | Build 2 | Build after spec edit | Total | About |
|---|---|---|---|---|---|---|
| OpenSpec | 20.5 | 17.7 | 7.9 | 5.8 | 64.6 (with one more build of 12.7) | 0.65 USD |
| Spec Kit | 47.2 | 19.8 | 12.1 | 5.3 | 84.4 | 0.84 USD |
| BMad | 30.9 | 73.9 | 47.5 | 44.3 | 196.6 | 1.97 USD |

- OpenSpec cost least. BMad cost about three times more, mainly in builds.
- BMad's first build cost most: 73.9 credits.
- No call hit the workshop cap of 150 credits.
- Day-1 manual runs used different steps per framework. They do not compare. Round 1: Spec Kit 43.6 credits, OpenSpec 74.8 (archive alone 28.2).
- One run on small demo code. The workshop says: not expected values for real tickets.
- The lab measured cost and time. Not spec quality.
- **Choice:** no ranking from this. The slice records credits per step (Section 1). Those numbers replace this table.
- **Choice:** per-framework `caps` defaults only if the slice shows a gap like this (12.9).
- OpenSpec is also the only framework with a full config block (10.3).
