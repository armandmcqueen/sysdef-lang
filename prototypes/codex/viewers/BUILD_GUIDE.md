# Build guide for sysdef viewer prototypes

Read this before building or reviewing a prototype. The plan with every prototype's
thesis and design is `PLAN.md`
(sections "P1 …" to "P18 …"). The plan is the spec: each design element is there because it
serves the thesis. Build what it says; do not add features it does not ask for.

## What these are

Eighteen different ways to read one sysdef: the Codex model in `../hl/` and `../fsl/`
(YAML; language spec at `~/code/sysdef-lang/SPEC.md`). The reader is one person who builds
agent harnesses and wants to learn how Codex works, in general and in specific detail, and
to answer specific questions about it. They found the raw YAML very hard to read. They
will judge each prototype on whether it makes the content easier to understand. They do
not want to spend time on a prototype until it is worth their time, so the bar is: it
loads, it covers the full model, it is legible, and its thesis is visibly demonstrated.

## Hard rules

1. **Only the sysdef is input.** No outside knowledge of Codex, no other projects, no web.
2. **No magic.** Everything on screen is one of three things, and is labelled as such where
   it is not obvious:
   - *source*: the YAML's own words and structure;
   - *computed*: mechanical results (counts, backlinks, orderings, word/pattern matches) —
     show what was matched;
   - *read by an LLM*: a claim an LLM made from the text, ALWAYS shown with its verbatim
     quote and a link to the entity it came from. It only exists if `derive.py`'s grounding
     check passed it.
   If something cannot be extracted, do not show it. Show the gap ("no link found", "the
   sysdef does not say") instead of filling it.
3. **Never write content by hand.** Do not type summaries, labels for Codex concepts, or
   example data into a page. Page chrome (titles, column headers, instructions) is fine.
4. **Do not edit shared files**: `common.js`, `common.css`, `build_model.py`, `derive.py`,
   `llm.py`, `serve.py`, `model.json`, `index.html`, other prototypes' files. If you need
   something from them, work around it locally and say so in your report.
5. **Rough edges are fine; broken is not.** No console errors, no empty states on the full
   model, no unreadable overlapping text, nothing that needs explaining to be used.

## Files

Each prototype owns: `pNN-<name>.html` (one self-contained page; inline `<style>`/`<script>`
plus `common.css`/`common.js`), and if it needs LLM-read data, `tasks/<name>.py` and the
`derived/<name>.json` it produces.

Served by `uv run serve.py --detach`, which prints the address (`--status` shows it again). Pages are
plain HTML + vanilla JS. CDN libraries are allowed (d3, mermaid) when they earn their place.

## model.json (read via `await SD.load()`)

```
meta      { source_hash, files, names, references, kinds, findings }
entities  { "<FQN>": { fqn, name, kind, owner, layers: { hl?: REC, fsl?: REC } } }
          kind: unit | actor | must | must_not | data | behavior | config
          (kind can differ per layer: use REC.kind)
  REC (every kind)  { kind, file, line, text }      text = all prose of that entry
  REC unit          + { description, external, connects_to:[{target,text}],
                        components:[FQN], actors:[FQN], must:[FQN], must_not:[FQN],
                        data:[FQN], behavior:[FQN], config:[FQN] }
  REC actor         + { description, connects_to }
  REC behavior      + { intro, steps:[{ n:"3", text, sub:[{ n:"a", text }] }] }
  REC data/config   + { entry: { description?, type?, default?, fields?: {name: entry} } }
refs        [{ src, layer, target, via: "connects_to"|"prose", field, sentence, step?, path? }]
step_links  [{ src, layer, src_step, target, target_step, sentence }]   (only 6 exist)
tokens      [{ src, layer, sentence, token, step?, path? }]   backticked code names
numbers     [{ src, layer, sentence, value, step?, path? }]   numbers with units
files       [{ src, layer, sentence, file, step?, path? }]    file paths mentioned
crates      [{ src, layer, sentence, crate, step?, path? }]
strata      [{ src, layer, sentence, stratum, trigger, step?, path? }]
            stratum: legacy | experimental | versioned | feature-gated
sentences   [{ src, layer, sentence, step?, path? }]   every sentence the loader scanned (the denominator)
field_names [{ src, layer, path, name }]       every field key of a data/config entry
defaults    [{ src, layer, path, value }]      every `default:` of a data/config entry

`path` (data/config entries only) says where inside the entry the match sits:
"description", "type", "default", or "fields.<name>[.fields.<name>…].description|type|default".
`sentence` never crosses a field boundary. `step` is set for matches inside a behavior step.
```

Measured facts worth knowing: 59 HL units, 132 FSL units, 187 behaviors (157 with numbered
steps), 223 requirements, 193 data entries, 116 config entries, 741 references. Only 34
behaviors reference another behavior; only 38 FSL requirements and 45 data entries are
referenced by anything. So most cross-links are NOT in the YAML.

## common.js (global `SD`) — use it, do not reinvent it

- `await SD.load()` → model. Then `SD.E` (entities), `SD.out[fqn]` / `SD.back[fqn]` (refs
  from / to), `SD.root`.
- `SD.rec(fqn, layer?)` layer record (FSL preferred), `SD.kind(fqn)`, `SD.short(fqn)`
  (drops the `Codex.` prefix), `SD.unitOf(fqn)`, `SD.children(fqn)`, `SD.subsystem(fqn)`,
  `SD.subsystems()`, `SD.color(fqn)` (one stable color per subsystem — use it everywhere a
  subsystem appears), `SD.isExternal(fqn)`, `SD.describe(fqn, layer?)`,
  `SD.firstSentence(text)`, `SD.words(text)`.
- `SD.inline(text)` / `SD.prose(text)` — sysdef prose to HTML; `[FQN]` becomes a chip.
  ALWAYS render sysdef text through these (class `prose` = serif = "the model's words").
- `SD.refChip(fqn, label?)` — a reference chip. Clicking any chip opens the source side
  panel (after `SD.wire()`); hovering shows the target's first sentence.
- `SD.renderEntity(fqn)` — the full typeset page for an entity (P1's renderer).
  `SD.renderEntry(fqn, layer)` one entry; `SD.stepsHtml(rec)`; `SD.entryBody(entry)`.
- `SD.panel.open(fqn, { quote, step })` — slide-over source panel, highlights the quote/step.
- `SD.header(title, thesis, ["source","computed","llm"])` — the top bar. Call it once.
- `SD.wire()` — installs click/hover behavior. Set `SD.onRef = (fqn) => …` first if a
  click on a reference should navigate in your page instead of opening the panel.
- `SD.label("source"|"computed"|"llm"|"hl"|"fsl")` — the honesty labels.
- `await SD.derived(name)` → `derived/<name>.json` or null; `.stale` if the sysdef changed.
  `SD.provenance(d)` — the "read by an LLM · model · kept/dropped" line; show it on any
  page that uses derived data. `SD.cite(c)` / `SD.quote(c)` — render a citation
  `{fqn, quote?, step?}` as a chip / as quote + chip.

Look at `p01-reader.html` for the house style: page skeleton, how `SD` is used, CSS scale.

## LLM-read data (`derive.py`)

`uv run derive.py <task>` runs `tasks/<task>.py` over the whole sysdef (prompt-cached) and
writes `derived/<task>.json` = `{ items: [...], meta: {...} }`. See `tasks/sequences.py`
for the pattern (`PROMPT`, optional `batches(model)`, optional `post(data, model)`).

The grounding check: anywhere in the output, an object with an `"fqn"` key is a citation,
deleted unless the FQN exists, its `"quote"` is verbatim in that entity's text, and its
`"step"` exists. An item whose `"cites"` list ends up empty is dropped. So: design your
JSON so every claim carries `{fqn, quote}` (plus `step` for behavior steps), and put a
`"cites"` list on any item that must not survive ungrounded. Use a key other than `fqn`
for a name that may legitimately be null.

Already derived (do not re-run; read them):
- `sequences` — per behavior: participants `{id,label,entity|null,words}` and messages
  `{from,to,label,fqn,step,quote,when?}`.
- `continuations` — `{from:{fqn,step,quote}, to:{fqn,quote}, confidence, why}` links
  between behaviors, plus `route`: `[{fqn, stage, quote}]`, the main path of a request.
- `requirements` — per requirement: `met_by:[{fqn,step?,quote}]`,
  `refined_by:[{fqn,quote}]` (HL → FSL), `note`.
- `nouns` — per data entry: `plain`, `usage:[{fqn,step?,quote,op}]`,
  `transitions:[{from,to,trigger,fqn,quote}]`.

LLM calls cost money and minutes. Test a new task with `--only 1` first.

## Verifying your work (required)

Open your page in Chrome with the chrome-devtools tools (`new_page` with
`background: true`, `resize_page` to 1440×900, `take_screenshot`,
`list_console_messages`). Look at the screenshot as the reader would: is the text legible,
is anything overlapping or cut off, does the first screen show the thesis at work? Click
through the main interactions. Fix what you see. Close your page when done.

## Your report

Keep it short: what you built, what you verified (and how), what does not work or is
thin, any place the data could not support the plan's design (say exactly what and how
you handled it), and anything you needed from shared files.
