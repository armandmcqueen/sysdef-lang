# What the eighteen prototypes showed

Written at handover (2026-12-12). One section per prototype: what it showed about reading
a sysdef, its known flaws, and what it revealed about the language. Every prototype was
built, reviewed by an independent agent that used it cold, fixed, and then checked by hand.

## The headline finding

Most cross-links a reader needs are **not in the YAML**. Measured on the Codex model:

| | In the YAML |
|---|---|
| Behaviors that reference another behavior | 34 of 187 |
| FSL requirements referenced by what keeps them | 38 of 148 |
| HL requirements with a same-named FSL requirement | 8 of 75 |
| Data entries referenced by anything | 45 of 190 |
| Config entries referenced by anything | 18 of 116 |

So every view about flow, guarantees, data usage or settings has to read links out of prose.
An LLM does that well when each claim must carry a verbatim quote that a program checks
against the cited entity and step: across about 4,000 citations in the final data, fewer
than 30 failed the check. The check proves the words are there, not that the claim follows.
Hand-checks by builders and reviewers found the LLM's reading right in direction and
substance, with three recurring soft errors: a quote that covers one clause of a
multi-clause claim, a qualifier dropped (a version, a condition), and an end of an
interaction inferred where the prose is passive. Each page shows the quote so these are
visible.

## Shared lessons

- **Show the whole sentence or step, mark the quoted span.** Bare quote fragments were the
  most repeated review complaint, on six prototypes.
- **Gaps are claims too.** "The sysdef does not say X" was wrong about a quarter of the
  time until a second adversarial pass tried to refute each gap (P5).
- **A straight chain is the wrong shape for flow.** The request path is a call tree (P3).
- **Keyword methods cannot tell what is current** (P18), only what is marked.
- **Field-level scanning matters.** Flattening a data/config entry into one string
  mislabels a quarter of matches inside it (found by P15, fixed in the loader).

## Per prototype

**P1 Typeset reader.** The control. Typesetting alone solves a large share of the problem:
fixed section order, real numbered steps, schema tables, hover on references, backlinks.
Every other page reuses its renderer as the source panel. Language: a name can be a
requirement in the HL and a behavior in the FSL (`Safety.Approvals.human-checkpoint`).

**P2 Drill-down atlas.** Works as a home base. The most useful thing it shows is which
parts exist only in the FSL ("14 parts, 4 in the HL"). Lines between boxes are noise unless
one box is hovered; the ranked pair list does the work.

**P3 Follow the request.** A 38-press walk down the call tree from the client to the
sandbox. Of 17 joins: 4 are in the YAML, 8 are LLM-read, 1 is a bridge, 3 are weak and 1 is
not connected. The walk cannot say how command rules are evaluated, where recorded items
go, how events reach the client, or what spawns the sandboxed process. Known flaw: the
unwind ends on the first stage's last step. Language: behaviors need structured hand-offs.

**P4 Behavior sequence diagrams.** Clearly better than the steps when a step packs
branching or looping prose (sampling, the turn loop); no better for linear checklists.
A third of arrows are self-arrows. 325 of 927 arrows have an end the step does not name.
Known flaw: a consequence can be dropped within a step (the diagram is not complete).

**P5 Scenario casebook.** 25 situations as cited traces; story first, quotes on hover.
After the second pass, 14 gaps remain and ten checked were truly unstated: they are a list
of where the sysdef is silent (crash recovery above all). Known flaw: in the sub-agent
limits scenario a gap presupposes a refusal the trace never states. The list of situations
was proposed by an LLM and edited after review.

**P6 Problems and answers.** 36 problems named the way a harness builder searches. 30 have
a reason the sysdef states; real "chosen over" alternatives are rare (10) and many are
legacy forms. Half the FSL is cited by no card, shown on the page. Language: rationale is
recorded mostly as consequence clauses ("so …"), rarely as a deliberated choice.

**P7 Invariant ledger.** 215 requirements: 38 where the sysdef itself says how it is met,
110 where an LLM found evidence for every clause, 53 for some clauses, 14 none. Where the
sysdef names the mechanism, the LLM independently cited the same entry in 34 of 38.
"Every clause" is the LLM's own grading; a hand-check found 5 of 8 such links solid.
Language: the "meet it by reference" convention is followed about a quarter of the time.

**P8 The nouns.** A ranked glossary of 193 data entries with who creates, reads and updates
each. Only 9 entries have state transitions the prose describes. Only 8 references exist
between data entries, so there is no data-model graph to draw. Language: data lifecycles
are mostly not recoverable from prose.

**P9 Knobs.** The approval rules run as a decision table: 83 rules from four behaviors,
each quoting its step; nine cases checked against the prose all match. 13 rules are
inferences by exclusion, marked. Catalog: only 21 of 116 settings state their real key.
Known flaw: the extraction is at the size limit of a single LLM reply. Language: decision
tables and "who may set this" want structure.

**P10 Annotated essay.** Eleven chapters, 369 sentences, each with its own quote. Reads as
an essay with a thread; still dense. Known flaws: six chapters run slightly over 900 words;
a few terms are used before they are defined; in a twelve-sentence check ten were fully
supported and two added a small detail. One sentence was removed by the check.

**P11 Ask the tree.** Direct, grounded answers in about 20 seconds; says "the sysdef does
not say" when it should. Citations are checked live in three states (verified, right quote
under the wrong name, not found). Known flaw: nothing detects a claim with no citation.

**P12 Terminal CLI.** `show`, `find`, `refs`, `backrefs`, `path`, `steps`. Answers most
lookups in one command once names resolve loosely (`approval_policy` finds
`approval-policy`). `path` often has to ignore direction, which is itself a finding.

**P13 HL as the spine.** The most direct test of the two-layer idea, and it holds: the HL
is a good 21-minute read on its own, and unfolding the FSL beneath each part works.
80 of 132 FSL units have no HL counterpart. Requirement pairings are LLM-read and a few
are loose (shown side by side so the reader can judge).

**P14 Dependency matrix.** The HL is a clean layering (no back-references among declared
connections). The FSL is not: 81 of 326 cross-subsystem references point backwards and 78
of those are unavoidable, because 32 pairs of subsystems refer to each other both ways.
Config, Safety and Core are the most referenced.

**P15 Back-of-book index.** 2,608 names (backticked tokens, field names, entry names), 203
limits and defaults, and a map from units to the files and crates the text mentions.
Language: code names, real config keys and source locations have no field of their own.

**P16 Roles.** Solid for the Administrator (10 promises that say what can be enforced);
long for the User; honestly thin for the Integrator, which the sysdef names once. Word
matching has known errors, listed on the page. The role's real vocabulary ("the person",
"managed", "requirements") is only reachable through the LLM pass.

**P17 Replay.** The weakest of the flow family, as expected. It shows where a request is
on a fixed map and how far each step reaches; it does not explain more than P3. 72 frames
for the main path. Known flaws: one branch (HTTP for the model call) is picked by the page
so the stage is not empty; loop bodies play once; unit names clip in a short window.

**P18 Strata: variants and status.** The original thesis (read only what is current) is
not supportable by keywords: a keyword cannot tell which version is current. Reframed to
show versions and features side by side with the status the sysdef itself states. About 4%
of sentences carry a marker; the multi-agent version table is the most useful part.
Language: variants and versions need a tag.
