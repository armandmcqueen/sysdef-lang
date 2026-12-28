# Eighteen ways to read the Codex sysdef — prototype plan (second pass)

## Executive summary

**Outcome.** Working, runnable prototypes, each a different answer to "how should a person
read a sysdef?". All run on the real Codex model on this branch (HL: 59 units, FSL: 132
units, about 7,600 lines of YAML). They open from one local launcher page that states each
prototype's thesis, so you can compare them side by side.

**What changed in this second pass.**
- I measured each design's assumptions against the data. **Six of the original twelve
  rested on links the YAML mostly does not contain** (P3, P4, P7, P8, P9, and P2's form).
  None needs replacing, but all six are redesigned below so they say honestly what is read
  directly from the YAML and what an LLM reads out of the prose.
- **Six new options added** (P13–P18). Four of them are fully deterministic.
- **A stronger grounding rule.** Every LLM-derived claim must carry a verbatim quote from
  the unit it cites, and the build fails if the quote is not actually in that unit's text.
  Checking only that a name exists was too weak.
- **A source audit** (the "No magic" section) lists, per prototype, where every displayed
  piece of information comes from and what is deliberately not shown because it cannot be
  extracted.

**What the prototypes are for, in priority order** (from your answers):
1. Learning how Codex works, both in general and in specific detail.
2. Answering specific questions about Codex.
3. Secondary: learning where the sysdef language helps or strains.

**The eighteen, by the idea that organizes each one:**

| # | Prototype | Organizing idea | Where the content comes from |
|---|---|---|---|
| P1 | Typeset reader | The source, typeset (the control) | YAML only |
| P2 | Drill-down atlas | Space: HL and FSL as two zoom levels | YAML only |
| P3 | Follow the request | One path, walked across behaviors | YAML links plus LLM-read links (quoted) |
| P4 | Behavior sequence diagrams | Who talks to whom, step by step | LLM reading of each behavior (quoted) |
| P5 | Scenario casebook | "What happens when…" situations | LLM composition (quoted) |
| P6 | Problems and answers | Codex as answers to agent-harness problems | LLM composition (quoted) |
| P7 | Invariant ledger | The guarantees, and how each is met | YAML links (about a quarter) plus LLM-read links (quoted) |
| P8 | The nouns | Data, its states and who touches it | YAML, plus LLM-read usage (quoted) |
| P9 | Knobs | Settings and what they change; Safety simulator | YAML and text search; LLM-read table for the simulator |
| P10 | Annotated essay | Narrative first, tree as footnotes | LLM writing (quoted citations) |
| P11 | Ask the tree | Your question first | Live LLM (quoted citations) |
| P12 | Terminal CLI | Fast lookup from the shell | YAML only |
| P13 | HL as the spine | The 20-minute HL read, each part expandable into its FSL | YAML, plus LLM-read links (quoted) |
| P14 | Dependency matrix | Architecture as a grid of who depends on whom | YAML only |
| P15 | Back-of-book index | Code names, numbers and file paths, indexed | YAML only (pattern matching) |
| P16 | Roles | The system from each actor's seat | YAML and word matching; optional LLM pass |
| P17 | Replay | A flow played as motion on the map | Reuses P4's extracted sequences |
| P18 | Strata | Current, legacy and experimental, told apart | YAML only (keyword matching) |

**Core decisions.**
- **One shared substrate.** A Python loader turns the YAML into a single `model.json`.
  Every prototype reads that file. This shared core is also the seed of a generic tool.
- **Three honest labels on screen**, used everywhere: *source* (the YAML's own words),
  *computed* (mechanically derived: counts, backlinks, text matches) and *read by an LLM*
  (always with its quote and a link to the unit it came from).
- **Only the sysdef as input.** No outside code, docs, or other projects go into any
  prototype, its prompts or its derived data.
- **Stack.** Standalone HTML with vanilla JS and a few CDN libraries. The tooling is Python
  `uv` scripts. One detachable local server serves the pages plus the endpoint P11 needs.

**Scope boundaries.** Prototypes with rough edges, not polished tools. No changes to the
sysdef-lang repo or the site. P9's simulator covers Safety only.

**Risks accepted.**
- **An LLM can still misread prose.** The quote check proves the words exist in the cited
  unit, not that the conclusion follows. Quotes are shown beside every derived claim so you
  can judge at a glance.
- **P3, P4 and P17 share one extraction.** If reading interactions out of behavior prose
  turns out unreliable, all three weaken together. M2 tests this early.

**Gates.** Four milestones, each ending in a demo (see Mini milestones).

## Context

The Codex sysdef is accurate and dense, but the YAML is hard to read. The difficulty has
several layers, and each prototype attacks a different one:

- **Syntax.** Block scalars, indentation and `[Fully.Qualified.Name]` references make it look
  like data, not writing. (P1)
- **Locality.** Each fact lives next to the piece it describes, which is good for writing. A
  reader has to assemble one mechanism from many units. (P2, P3, P4, P5, P14, P17)
- **Missing reading order.** The tree is a reference work and has no on-ramp. (P3, P10, P13)
- **The wrong organizing principle for the question.** Ownership answers "what is part of
  what". A learner also asks what can go wrong (P5), which problem this solves (P6), what is
  guaranteed (P7), what the state is (P8), what a setting changes (P9), what each role can
  do (P16), what is current versus legacy (P18), where a code name appears (P15), and their
  own question (P11, P12).

## What the data actually contains (measured)

These numbers drove the second-pass corrections.

| Fact about the FSL | Count | What it means for the designs |
|---|---|---|
| Units / behaviors / requirements / data / config | 132 / 187 / 148 / 190 / 116 | Plenty of material of every kind |
| Behaviors written as numbered steps | 157 of 187 | Step-based views cover most behaviors; the other 30 are shown as prose |
| Behaviors that reference another behavior | 34 of 187 (57 links) | **A behavior "call graph" barely exists in the YAML.** `Router.dispatch` and `Orchestrator.run` reference no behaviors at all. P3's original design was wrong |
| Behaviors that reference two or more other units | 23 of 187 | Diagram participants must be read from prose ("the model" appears 111 times unbracketed). P4 changed |
| Requirements cited by any prose | 38 of 148 | "How it is met" is in the YAML for only a quarter. P7 changed |
| HL requirements with a same-named FSL requirement | 8 of 75 | HL-to-FSL requirement links are not in the YAML. P7 and P13 changed |
| Data entries cited by any prose | 45 of 190 | "Who touches it" mostly has to be read from prose. P8 changed |
| Data entries with a state list / with fields | 32 / 73 | State and schema views cover a subset, not everything |
| Config entries cited by a reference | 18 of 116 | "What this changes" needs text search on the real key. P9 changed |
| Config entries with a default / with the real key in backticks | 72 / 81 | The catalog is well supported |
| Config entries that say who may restrict them | 7 | "Admin lock" is shown only on those 7 |
| Sentences stating a reason ("because", "rather than", "instead of") | about 60 | P6's "why" exists but is modest; "rejected alternative" appears only where stated |
| Distinct code names in backticks / `.rs` paths / crates / numbers with units | 1,997 / 53 / 48 / 108 | A rich literal index is possible. New P15 |
| Sentences marking legacy, experimental or versioned | about 150 | New P18 is feasible by keyword |
| HL entries naming "User" / "Administrator" | 39 / 10 | New P16 is deterministic on the HL; the FSL says "the user" in lower case |

A note on step links: NOTES.md says behaviors "constantly" point at single steps of other
behaviors. In the text this happens about 6 times, written as `[behavior] step N`. The
loader will parse those into exact step links, but they are far too few to carry a flow.

## Shared substrate (built first, used by all)

- **`build_model.py`** parses `hl/` and `fsl/` into `model.json`:
  - every named entity with its kind, layer, owner, and source file and line
  - references with source, target, kind (`connects_to`, or prose with the surrounding
    sentence) and layer
  - backlinks (the inverse of every reference)
  - behaviors split into numbered steps, nested sub-steps included
  - the HL and FSL views of each name, joined
  - backticked tokens, numbers with units, and file and crate mentions, each with its
    sentence (for P9, P15, P18)
  - content hashes
- **`derive.py`** is the harness for LLM precompute. It sends a prompt with the whole tree as
  context (prompt-cached), validates the output against a per-prototype JSON schema, and
  writes `derived/<prototype>.json` with provenance (model, date, prompt, source hash).
  - **The grounding check.** Every derived item must cite an entity by FQN, and where it
    makes a claim, include a verbatim quote from that entity. The validator confirms the
    entity exists and that the quote appears in its text (ignoring whitespace). An item that
    fails is dropped and counted, and the count is shown on the page.
  - The model is `claude-opus-5-5`, using the `ANTHROPIC_API_KEY` already in your shell. Cost
    is reported from real usage after each milestone.
- **`common.js` / `common.css`**: load the model, render a unit (P1's renderer), FQN chips
  that open a source side panel, and the three labels (*source*, *computed*, *read by an
  LLM*) with the quote on hover.
- **`serve.py`** serves the pages, `model.json`, `derived/` and P11's `/api/ask`. It supports
  `--detach`, `--status` and `--stop`, on a port from the worktree's slot (adds a
  `sysdef_viewers` base port in `scripts/lib/slots.py`, `packages/devutils/src/slots.ts` and
  `SLOTS.md`).
- **`index.html`** is the launcher: each prototype with its thesis and best question.

**Location:** `agents/memory/claude/trusting-heisenberg-tss9jc/codex-sysdef/viewers/`.

## The eighteen prototypes

Each has the same parts: **Thesis**, **Best for**, **Design** (each element with why it
serves the thesis), **Second-pass verdict**, and **Would show**.

### P1 — Typeset reader (the control)

**Thesis.** Much of the difficulty is presentation, not content. Typeset the YAML as a
document with references as links, without changing a word, and it becomes readable. Every
other prototype has to beat this one.

**Best for.** Reading one unit closely.

**Design.**
- **One unit per page, in a fixed order:** description, actors, requirements, behaviors,
  data, config, children, connections. You learn where to look once.
- **Each field type gets its own form.** Requirements are a compact list with `must_not`
  marked. Behaviors are real numbered lists. Data and config are small tables of field,
  type, default and description.
- **References show the target's description on hover.** Most friction in the raw YAML is
  "what is that name?".
- **Backlinks section** ("Referenced by"). The data stores links only on the side that
  starts them; backlinks restore the other direction.
- **HL above FSL** when a name exists in both: intent first, then mechanism.
- **Left tree navigation** with ancestors expanded: "where am I?".

**Second-pass verdict: keep unchanged.** Entirely the YAML's own content. Realistic.

**Would show.** How much typesetting alone solves.

### P2 — Drill-down atlas

**Thesis.** The HL and FSL are the same names at two levels of detail. Showing them as zoom
levels on one map makes that physical, and gives each part a place you can remember.

**Best for.** "What are the big pieces, and what talks to what?" Also a home base.

**Design.**
- **Nested boxes, not circles.** Each unit is a rectangle containing its children.
  Containment shows ownership without drawing an edge. Rectangles hold a sentence of text;
  circles do not.
- **Three discrete levels, entered by clicking a box:** subsystems with the first sentence
  of their HL description; a subsystem's children with their requirement and behavior
  names; one unit's full content via P1's renderer.
- **Connections grouped to the current level.** Zoomed out, the 120 subsystem pairs are
  edges weighted by reference count. Inside a subsystem, they split into unit-to-unit links.
- **Click an edge to list the references behind it,** each with its prose.
- **External systems and actors sit outside the boundary box.**

**Second-pass verdict: changed form.** I originally specified circle packing with
continuous zoom. Circles waste space and cannot hold readable text, and continuous
semantic zoom is a polish sink. Boxes with three click-in levels deliver the same thesis
and are realistic to build. Content is unchanged and all from the YAML.

**Would show.** Whether spatial memory helps at this size.

### P3 — Follow the request

**Thesis.** You learn a system by following one thing through it. A request can be traced
from keystroke to changed file by moving from a step to the behavior that carries it on.

**Best for.** "What actually happens when I type a prompt?"

**Design.**
- **A stepper centered on the current step's text.** The step is the unit of understanding.
- **Two kinds of "continue into" link, drawn differently:**
  - *Source links* (solid): the 57 places where a step references another behavior.
  - *LLM-read links* (dashed): where a step names a unit and the LLM identifies which of
    that unit's behaviors continues the work. Each carries the quoted step text and the
    quoted opening of the target behavior, so you can check the join yourself.
- **Descend and return, like a call stack,** with breadcrumbs.
- **A mini map** (P2's layout, small) with the path taken drawn as a trail.
- **A default route** from `Codex.request-to-result` through the engine to the sandbox, so a
  first read has no decisions. The route is a list of links from the two kinds above, not
  new content. Where no link can be established, the route shows a visible break.

**Second-pass verdict: changed, and my original claim was wrong.** I called this
deterministic and said the references form a call graph. They do not: only 34 behaviors
reference another behavior, and the chain from `turn-loop` ends after `sample`. The
honest design needs the LLM to read which behavior continues a step. That is a real
reading task (the unit is named in the step and the candidate behaviors are few), and the
quote check applies. Realistic, with the breaks shown.

**Would show.** Whether a request can be followed end to end, and exactly where the sysdef
fails to connect one behavior to the next. That list is direct evidence for whether
behaviors need structured step links.

### P4 — Behavior sequence diagrams

**Thesis.** A behavior's prose hides its most important shape: which parties exchange what,
in what order. Extracted into a sequence diagram with every arrow tied to a step, the
interaction becomes visible at a glance.

**Best for.** "How do Turn, Router, Orchestrator and Approvals actually interact?"

**Design.**
- **A diagram for each behavior with numbered steps in which the LLM finds at least two
  parties.** The rest stay as prose.
- **Participants come in two visibly different kinds:** ones resolved to an entity in the
  tree (a unit, an actor, an external system) and ones the prose names but the tree has no
  entity for, shown with the prose's own words (for example "the host"). Nothing is forced
  into a name it does not have.
- **Every arrow is labelled with its step number and carries the quoted phrase.** Clicking
  highlights the step in the prose beside the diagram.
- **Branches and loops** ("if…", "until…") become `alt` and `loop` blocks.
- **List view** sorted by number of parties.

**Second-pass verdict: changed scope.** I originally said participants were "the referenced
units". Only 23 behaviors reference two or more other units, so that would have produced
almost nothing. Participants are named in the prose, mostly without brackets, so the LLM
must map them, and some will not map. I also dropped the "expand a call inline" toggle: it
depended on the call graph that does not exist. Realistic as revised.

**Would show.** Whether reading interactions out of prose is trustworthy. P3 and P17 depend
on the same answer.

### P5 — Scenario casebook

**Thesis.** A design shows most clearly at its edges. "What happens when the sandbox denies
a command?" pulls a thread through several units that ownership scatters.

**Best for.** "What does Codex do when X goes wrong or gets interrupted?"

**Design.**
- **About 25 scenarios, proposed by the LLM from situations the behaviors explicitly
  handle:** retries, denials, interrupts, crashes and resumes, compaction, sub-agent limits,
  policy conflicts.
- **Each scenario:** the situation in one sentence; a numbered trace where every line cites
  a behavior step with its quote; the outcome; the requirements it shows being enforced.
- **Grouped by kind of trouble,** tagged with subsystems.
- **"Where the trace is thin":** a line the LLM could not ground in a quote is not allowed
  as a trace line. It appears instead as a marked gap ("the sysdef does not say what happens
  between these two steps").

**Second-pass verdict: keep, with the gap rule made strict.** The FSL is rich in exactly
this material (retry rules, escalation, interrupt handling), so it is realistic. The risk is
the LLM bridging silently; the strict rule turns bridges into visible gaps.

**Would show.** Whether situation-first organization teaches faster, and where the model is
silent.

### P6 — Problems and answers

**Thesis.** Every agent harness faces the same recurring problems: input during a turn,
context overflow, tool safety, interruption, persistence and resume, retries, sub-agents,
extensibility. Organizing the sysdef by problem makes each of Codex's answers transferable.

**Best for.** "How does Codex solve the steering problem, and why that way?"

**Design.**
- **Problem cards (about 20), named in general terms.** The general name is what you search
  by.
- **Each card:** Codex's answer in a paragraph; the mechanism, as cited behaviors and data
  with quotes; **the stated reason**, shown only when the sysdef gives one, as a quote;
  **a stated alternative**, shown only when the sysdef names one ("rather than", "instead
  of", a legacy alias); related requirements.
- **Problem × subsystem matrix** as the index, computed from each card's citations.

**Second-pass verdict: keep, with expectations lowered on "why".** The sysdef states a
reason in roughly 60 sentences. So many cards will have a mechanism and no stated reason,
and the card will say "no reason recorded" instead of inventing one. The list of problems
is the LLM's grouping, labelled as such.

**Would show.** Whether a problem-first index helps, and how much rationale the sysdef
actually holds.

### P7 — Invariant ledger

**Thesis.** What makes Codex trustworthy is its guarantees. Reading the requirements from
system-wide promises down to how each is kept teaches the design from its purpose.

**Best for.** "What does Codex promise, and how does it keep each promise?"

**Design.**
- **A ledger of all 223 requirements,** grouped by the unit that states them, system first.
  A requirement applies to everything its unit owns, so that order is the YAML's own
  hierarchy.
- **"How it is met" has two clearly separate parts:**
  - *Source links:* prose that references the requirement, with the sentence. This exists
    for 38 FSL requirements.
  - *LLM-read links:* for the rest, the LLM proposes the steps or data that keep the
    promise, each with a quote.
- **"Refines" links from HL promises to FSL requirements** are LLM-read: both requirement
  texts are shown side by side as the evidence.
- **`must_not` visually distinct.**
- **A coverage strip:** source-linked, LLM-linked only, or no link found.

**Second-pass verdict: changed.** I described the "how it is met" column as deterministic
and said FSL requirements were grouped under the HL requirement they refine. Both were
overstated: only a quarter of requirements are cited, and only 8 HL requirements share a
name with an FSL one. Most of the ledger's links are therefore LLM-read. It stays
realistic, because pairing a promise with the step that keeps it is a reading task over
text that exists, and requirements with no link are shown as unlinked.

**Would show.** Whether purpose-first is a good on-ramp, and how rarely the spec's "meet it
by reference" convention is followed.

### P8 — The nouns

**Thesis.** You understand a system when you know its things: thread, turn, item,
submission, event, rollout, approval requirement. Learn the vocabulary before any behavior.

**Best for.** "What is a turn item versus a response item, and who produces each?"

**Design.**
- **A glossary index of all 193 data entries:** name, first sentence, owning unit.
- **An entry page per noun:**
  - **Fields table** where fields exist (73 entries).
  - **States as chips** where the type lists them (32 entries).
  - **Transitions,** only where the prose states how one state becomes another: the LLM
    extracts `state → state, on <trigger>` with the quote. A state diagram is drawn only
    then. I expect this for a minority.
  - **Who touches it,** in two labelled parts: source backlinks (45 entries have any), and
    LLM-read mentions in behaviors, each with its quote and, where the prose makes it clear,
    a create / read / update / persist label.
- **A "related nouns" graph** from references between data entries.

**Second-pass verdict: keep, with honest coverage.** The glossary, fields and states are
solid. "Who touches it" is thinner in the YAML than I assumed, so most of it is LLM-read.
Entries with no usage found say so.

**Would show.** Whether a noun-first vocabulary speeds up later reading.

### P9 — Knobs

**Thesis.** Much of Codex's behavior is chosen by its 116 settings. Presenting settings as
levers shows how configurable the design is, and a simulator for the Safety settings shows
that decision logic written as prose is really a table.

**Best for.** "If I set `approval_policy = never`, what happens to a command that hits the
sandbox?"

**Design.**
- **Catalog of every config entry** by subsystem: real key where the entry gives one (81),
  type, default (72), allowed values.
- **"Where this is mentioned":** computed, by reference (18 entries) and by searching all
  prose for the entry's real key. This is a list of mentions with sentences, not a claim
  about effects.
- **"Restricted by"** shown only on the 7 entries whose text names a restriction.
- **Policy simulator, a thin slice over Safety.** Inputs: approval policy, reviewer,
  granular switches, action type, exec-policy verdict. Output: the path through
  `requirement-mapping`, `route-request`, `attempt-with-escalation` and
  `escalate-on-denial`. The table is LLM-read from those four behaviors, each row quoting
  its steps. The output shows the step text of each branch taken.
- **Undecided combinations are listed, not guessed.**

**Second-pass verdict: changed in the catalog.** I promised "what this changes" and "who may
set this" for every setting. The YAML supports mentions for most and restrictions for 7, so
the catalog now shows mentions and makes no effect claims. The simulator is realistic: the
four Approvals behaviors spell the rules out in detail, and three cases will be hand-checked.

**Would show.** Whether settings-first is useful, and whether decision tables should be
structured in the language.

### P10 — Annotated essay

**Thesis.** People learn from narrative: motivation, then mechanism, in an order chosen for
understanding. An LLM can write the tour the tree lacks, if every paragraph is anchored to
the units it summarizes.

**Best for.** Your first hour with Codex.

**Design.**
- **About 8 chapters,** ordered by understanding, written plainly with few identifiers.
- **Margin citations with quotes.** Each paragraph's sources sit in the margin and open the
  unit.
- **"Go deeper" links** into the other views for the same topic.
- **Coverage gauge:** the share of FSL units the essay cites.

**Second-pass verdict: keep.** Summarizing text that exists is the most reliable thing on
this list. A paragraph with no valid citation is dropped by the build.

**Would show.** Whether a generated narrative can replace a human-written guide.

### P11 — Ask the tree

**Thesis.** Specific questions are best answered by putting the question first, if every
claim in the answer cites a unit you can open.

**Best for.** Ad hoc questions.

**Design.**
- **A question box; the answer as markdown** with FQN chips that open the source panel.
- **Citation check on every answer:** unresolved names are struck through and flagged.
- **"I can't find this in the sysdef" is a required answer** when the tree does not cover
  the question; the prompt forbids answering from general knowledge of Codex.
- **A few example questions** in the empty state.
- **Implementation.** `/api/ask` calls Anthropic's API with the serialized tree as a cached
  system prompt, and streams.

**Second-pass verdict: keep, with one addition.** The model knows things about Codex from
training. Without the "not in the sysdef" rule it could answer from memory and attach a
plausible citation. The rule plus the visible check keep it to the tree. I dropped the
"sources on the mini map" strip as decoration.

**Would show.** Whether question-first beats browsing for your second goal.

### P12 — Terminal CLI

**Thesis.** In a terminal, the fastest way to answer a lookup is a command.

**Best for.** "Where is `approval_policy` defined, and what mentions it?"

**Design.**

| Command | Answers |
|---|---|
| `show <name> [--depth N]` | "What is this?" One line per entry: `key: type = default — first sentence` |
| `find <text>` | "Where is this mentioned?" Names first, then prose |
| `refs <name>` / `backrefs <name>` | "What does it reference, and what references it?" |
| `path <a> <b>` | The shortest chain of references between two units, with each hop's prose |
| `steps <behavior>` | The numbered steps with references resolved inline |

Short suffixes resolve (`Approvals`), and ask when ambiguous.

**Second-pass verdict: keep.** All from the YAML. `path` only follows links that exist, so
it will sometimes report "no path", which is true.

**Would show.** Whether lookup speed beats presentation for specific questions.

### P13 — HL as the spine *(new)*

**Thesis.** The HL is already the best short explanation of Codex: about 4,100 words that a
person can read in 20 minutes. Nothing needs generating. Make the HL the page, and let each
part of it open the FSL that carries it out. You read intent at reading speed and pay for
detail only where you are curious.

**Best for.** A first complete read, with depth on demand. The difference from P10 is that
no narrative is generated: the words are the sysdef's own.

**Design.**
- **The whole HL as one continuous document,** in tree order: system, then each subsystem,
  then its inline children. One scroll, because it is short enough to read whole.
- **Each HL unit has an "open the mechanism" fold** that reveals the FSL unit of the same
  name. This join is by name and is exact for the 52 units both layers share.
- **Each HL requirement gets a fold too,** showing the FSL requirements and steps that
  carry it. These links are LLM-read (the same ones P7 uses), shown with both texts.
- **A depth meter in the margin:** for each HL unit, how many FSL words sit behind it. It
  shows where the detail is before you open anything.
- **FSL-only units listed at the end of each subsystem** ("the agent added these"). 80 units
  exist only in the FSL, and the reader should know they are there.

**Realism.** High. The unit join is exact; the requirement links reuse P7's derivation.

**Would show.** Whether the two-layer idea itself is the right reading interface. This is
the most direct test of the language's central design.

### P14 — Dependency matrix *(new)*

**Thesis.** Architecture is a dependency structure, and a grid shows it better than a
drawing. With subsystems as both rows and columns, layering, hubs and tangles appear as
patterns that a node-and-arrow diagram of 120 connected pairs hides.

**Best for.** "What depends on what? What is the core? Where are the tangles?"

**Design.**
- **A 16 × 16 grid of subsystems** (plus the 6 external systems). Each cell holds the number
  of references from the row to the column, shaded by count.
- **Rows ordered so that dependencies fall below the diagonal as far as possible.** Anything
  above the diagonal is a back-reference, which is where cycles live. The ordering is a
  standard computation on the counts.
- **Row and column totals:** who leans on the most things, and who is leaned on most
  (Auth, AppServer and Config.Requirements top the list).
- **Click a cell to list its references** with their prose. **Click a row header** to expand
  that subsystem into its own units, keeping the grid readable while allowing depth.
- **A toggle between `connects_to` only and all references.** Declared connections are the
  intended architecture; prose references are the actual coupling. The difference is itself
  informative.

**Realism.** High. Entirely computed from references in the YAML.

**Would show.** Whether Codex has a clean layering, and whether a matrix beats the map (P2)
for architecture questions.

### P15 — Back-of-book index *(new)*

**Thesis.** Specific knowledge is found through literal tokens. The FSL names 1,997 distinct
code identifiers in backticks, 53 source files, 48 crates and about 100 concrete limits. A
back-of-book index over those turns the sysdef into something you can enter from a word you
saw in Codex's code or docs.

**Best for.** "I saw `TurnContext` / `stream_max_retries` / `orchestrator.rs`. What is it?"
and "What are all the timeouts and limits?"

**Design.**
- **Identifier index:** every backticked token, alphabetical and filterable, with each
  place it occurs and the sentence around it. Tokens that occur in several units show how a
  concept spans the system.
- **Numbers table:** every number with a unit (seconds, tokens, retries, bytes, percent),
  sortable, with its sentence and owning unit. Limits and defaults are what you need when
  comparing designs, and they are buried in prose.
- **Code map:** each unit with the files and crates its text names, and the reverse (file to
  units). It connects the sysdef to the repository for anyone reading the code alongside.
- **Every row links to the entry in P1's renderer** at the matching sentence.

**Realism.** High. Pattern matching on the text. The limits are stated: it finds only what
is written in backticks or as a number with a unit, and a file listed is one the text
mentions, not a verified location.

**Would show.** Whether literal lookup is a main entry point, and whether the language wants
first-class fields for code names and source locations.

### P16 — Roles *(new)*

**Thesis.** Codex makes different promises to different people. The User is promised
control and containment, the Administrator a policy floor, the Integrator a stable
protocol. Reading the system from one role's seat gives a small, coherent slice that
answers "what does this mean for me?". The spec anticipates this view.

**Best for.** "What can an Administrator actually enforce?" "What is the User promised?"

**Design.**
- **One page per actor** (User, Administrator, Integrator), opening with the actor's own
  description and declared connections from the YAML.
- **"Promises that name this role":** every requirement whose text names the actor. On the
  HL this is exact word matching (User in 39 entries, Administrator in 10).
- **"What this role does":** behavior steps that name the role. The FSL writes "the user" in
  lower case, so this is word matching on both spellings, shown with the sentence.
- **"Surfaces this role touches":** the units the actor connects to, and what those connect
  to, one hop.
- **Thin for the Integrator, and shown as thin.** The YAML names the Integrator only in its
  own definition, so its page is its two connections (Sdk, AppServer) and their content.
- **Optional LLM pass:** entries that concern a role without naming it, each with a quote,
  kept in a separate labelled section.

**Realism.** Medium to high. The word-matched core is solid for User and Administrator. The
Integrator page will be visibly sparse, which is an accurate picture of the data.

**Would show.** Whether role-based slices are a useful way in, and how well the model
actually ties behavior to actors.

### P17 — Replay *(new)*

**Thesis.** A flow is a thing that happens over time, and a static diagram makes you
reconstruct the motion in your head. Playing a behavior as movement across the map, one
message at a time with its step text as a caption, shows order and distance directly.

**Best for.** "Show me a turn happening."

**Design.**
- **P2's box map as the stage,** at subsystem or unit level depending on the behavior.
- **Each frame is one message from P4's extracted sequence:** a marker travels from sender
  to receiver, both boxes light, and the caption shows the step number and its quoted text.
- **Play, pause, step forward and back, and a scrubber.** Stepping matters more than
  playing: you set the pace.
- **A trail of visited boxes builds up,** so the end state shows the flow's whole footprint.
- **Participants with no entity in the tree** appear in a side lane with the prose's words,
  as in P4.
- **A picker of behaviors,** and the P3 default route as a longer multi-behavior replay.

**Realism.** Medium. The animation is straightforward. Its content is exactly P4's
extraction, so it is as trustworthy as P4 and no more. It is built after P4 is judged.

**Would show.** Whether motion adds understanding over a static sequence diagram, or is only
pleasant.

### P18 — Strata *(new)*

**Thesis.** Codex is a system in motion. Its sysdef describes three multi-agent versions,
legacy aliases, experimental features and feature-gated mechanisms next to the current
design. A learner cannot tell what to ignore. Marking each sentence's stratum lets you read
only what is current, or study only what is in flux.

**Best for.** "What is the current way, and what is leftover?"

**Design.**
- **Every sentence is tagged by keyword:** legacy ("legacy", "older", "alias", "no longer",
  "deprecated"), experimental ("experimental"), versioned ("V1", "V2", "V3"), feature-gated
  ("feature `…`"). About 150 sentences match. Each tag shows the word that triggered it.
- **A lens on P1's reader:** show everything, dim the non-current, or show only one stratum.
  Reading the FSL with legacy dimmed is the main use.
- **A summary page:** each subsystem with its counts per stratum, as a bar. It shows where
  the churn is concentrated.
- **A version table for the versioned families** (multi-agent, realtime, Guardian): the
  sentences about each version side by side.

**Realism.** High. Keyword matching, with the trigger word visible. It will miss sentences
that describe old behavior without a marker word, and it tags a sentence, not a mechanism.
Both limits are stated on the page.

**Would show.** How much of the model is non-current, and whether the language needs a way
to tag variants (NOTES.md finding 10).

## No magic: where every displayed thing comes from

Three kinds of content, and nothing else, appear in any prototype:

1. **Source.** Words and structure in the YAML.
2. **Computed.** Mechanical results: counts, backlinks, orderings, word and pattern matches.
   Each shows what was matched.
3. **Read by an LLM.** A claim the LLM made from the text, always with a verbatim quote that
   the build has confirmed is in the cited unit.

| # | Source / computed | Read by an LLM | Not shown, because it cannot be extracted |
|---|---|---|---|
| P1 | Everything | Nothing | — |
| P2 | Everything | Nothing | Runtime structure such as processes or threads |
| P3 | 57 behavior links, steps, map | Which behavior continues a step | A continuation the text does not support: shown as a break |
| P4 | Steps | Parties, messages, branches | Message payloads or timings not in the prose |
| P5 | Cited steps | Scenario list, trace assembly | Any unquoted bridging step: shown as a gap |
| P6 | Citations, matrix | Problem grouping, answer summary | Reasons or alternatives the text does not state |
| P7 | Requirements, 38 "met by" links | Remaining "met by" and "refines" links | Whether a guarantee truly holds in the code |
| P8 | Glossary, fields, states, 45 backlink sets | Transitions, usage labels | Lifecycles the prose does not describe |
| P9 | Catalog, mentions | Simulator decision table | Effects of a setting beyond mentions; undecided combinations |
| P10 | Citations, coverage | The prose | Any paragraph without a valid quote: dropped |
| P11 | Citation check | The answer | Anything not in the tree: must answer "not in the sysdef" |
| P12 | Everything | Nothing | — |
| P13 | HL text, unit join | Requirement links (shared with P7) | — |
| P14 | Everything | Nothing | Dependencies the model does not reference |
| P15 | Everything | Nothing | Identifiers not in backticks; verified file locations |
| P16 | Word-matched entries, connections | Optional implicit-role entries | Role involvement the text never mentions |
| P17 | Map | Reuses P4 | Same as P4 |
| P18 | Everything | Nothing | Legacy behavior with no marker word |

Two things an agent genuinely could not get from the sysdef are excluded from every
prototype: anything about the real Codex source code beyond what the sysdef says, and any
measure of whether the sysdef is correct.

## Assessment summary

| # | Verdict | Realism |
|---|---|---|
| P1 Reader | Keep | High |
| P2 Atlas | Changed form: boxes and click-in levels, not circles and continuous zoom | High |
| P3 Follow the request | Changed basis: links are partly LLM-read; breaks shown | Medium |
| P4 Sequence diagrams | Changed scope: participants read from prose; inline expansion dropped | Medium |
| P5 Scenarios | Keep; unquoted lines become gaps | Medium to high |
| P6 Problems | Keep; "why" only where stated | Medium to high |
| P7 Ledger | Changed: most links are LLM-read, labelled | Medium to high |
| P8 Nouns | Keep; usage mostly LLM-read; transitions for a minority | High for glossary, medium for usage |
| P9 Knobs | Changed: catalog shows mentions, not effects | High for catalog, medium for simulator |
| P10 Essay | Keep | High |
| P11 Ask | Keep; added "not in the sysdef" rule | High |
| P12 CLI | Keep | High |
| P13 HL spine | New | High |
| P14 Matrix | New | High |
| P15 Index | New | High |
| P16 Roles | New | Medium to high |
| P17 Replay | New; depends on P4 | Medium |
| P18 Strata | New | High |

Nothing is replaced outright. If you want to cut, the weakest candidates are **P17**
(it adds motion to P4 and nothing else) and **P16** (thin for one of three roles).

## Mini milestones

**M1. Substrate and everything that needs no LLM.**
- `build_model.py`, `serve.py`, `index.html`.
- P1 Reader, P2 Atlas, P12 CLI, P14 Matrix, P15 Index, P18 Strata.
- Test: the loader reproduces `check.py`'s totals (76 files, 854 names) and resolves every
  reference; each page loads on the full model; CLI commands run on named examples.

**M2. The derive harness and the flow family.** This milestone tests the riskiest
assumption first.
- `derive.py` with the quote validator.
- P4 Sequence diagrams, P3 Follow the request, P17 Replay.
- Test: the validator rejects a fake name and a fabricated quote (fixtures); I hand-check
  five diagrams against their prose and report every error found; the P3 default route is
  walked end to end with its breaks listed.

**M3. Structure with LLM-read links.**
- P7 Ledger, P13 HL spine, P8 Nouns, P9 Knobs and simulator, P16 Roles.
- Test: all artifacts validate; the simulator matches three cases hand-checked against the
  Approvals prose; counts of source-linked versus LLM-linked versus unlinked are reported.

**M4. Narrative and live.**
- P5 Scenarios, P6 Problems, P10 Essay, P11 Ask.
- Test: all artifacts validate; P11 answers five questions with citations resolving and
  correctly says "not in the sysdef" for one question the tree does not cover; I spot-check
  three items each from P5, P6 and P10 and report what I find.

## Risks

- **An LLM misreads prose.** The quote check proves the words exist, not that the
  conclusion follows. Quotes are shown beside every claim, each milestone includes a
  hand-check, and results are reported with errors.
- **The flow family may not hold up.** If M2's hand-check shows frequent errors, P3, P4 and
  P17 are reported as failed experiments, which is a finding about the language and not a
  reason to paper over them.
- **Time sinks.** P2's layout and P17's animation. Bound: boxes laid out by a library
  treemap, straight-line motion, no custom layout engine.
- **Cost of LLM precompute.** Roughly 12 generation runs over the cached tree plus retries.
  Reported from real usage; no estimate up front.
- **Port allocation** touches shared slot files kept in sync by an existing test.
- **The data may change.** Artifacts store the source hash and show as stale.
- **No deployment impact.** Nothing ships to the site, CI, Vercel or K8s.

## Completion criteria

- Every approved prototype runs from the launcher on the full Codex model (P9's simulator
  covers Safety only).
- `build_model.py` and `derive.py` re-run from a clean checkout with one command each, and
  every derived artifact validates.
- `serve.py` supports `--detach`, `--status` and `--stop` on a slot port; the slot table is
  updated in all three places and its test passes.
- The viewers folder has a README: how to build, derive, serve, and what each prototype is.
- Branch memory (`state.md`, `log.md`) is updated.
- A findings note per prototype records what it showed, including dropped-item counts from
  the validator and what it revealed about the sysdef language.

## Assumptions

- **Location.** `codex-sysdef/viewers/` on this PR branch, beside the data. Moving later is
  cheap because the prototypes only read `model.json`.
- **Model.** `claude-opus-5-5` for precompute and P11, from your shell's `ANTHROPIC_API_KEY`.
- **CDN libraries** are fine for local prototypes.
- **No tests beyond the build and validation checks** in the milestones.
- **Hand-picked defaults.** P3's default route start and P10's chapter list are choices, and
  shown as such.

## Open questions

1. **How many to build.** All eighteen, or do you want to cut some first? My two weakest are
   P17 and P16.
2. **Milestone stops.** Stop for a demo after each of the four milestones, or run them back
   to back?
