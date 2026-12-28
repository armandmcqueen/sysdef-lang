"""P5: a casebook of "what happens when ..." scenarios, each a trace of cited sysdef text.

Two LLM stages, both grounded:

1. Traces (derive.py's normal batches). A trace line exists only as a citation
   (fqn + verbatim quote, + step when it is a numbered behavior step) with a plain statement
   attached. A line may cite ANY entity: a behavior step, a behavior's intro, a requirement,
   a data or config entry, a unit's description or connection text. Where nothing states
   what happens, the LLM emits a gap marker instead of a line.
2. Gap verification (run from `post`, by importing derive.call, the way problems.py and
   essay.py chain calls). Each gap goes back to the LLM with an adversarial brief: find a
   quote anywhere in the sysdef that answers it. A gap answered by a quote that passes the
   grounding check becomes a cited trace line marked `recovered`; only gaps that survive
   stay gaps, and each survivor carries `searched`, the entities the second pass looked in.

Nothing disappears silently: a line whose citation fails the check is replaced, in place,
by a `removed` marker, and the scenario records how many.
"""
import re
import sys
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

HERE = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(HERE))
import llm  # noqa: E402

CATEGORIES = ["interruption", "failure", "permission", "scale", "other"]

PROMPT = """Task: write a casebook of scenarios: concrete situations at the edges of this system (something goes wrong, is refused, is interrupted, or hits a limit) and exactly what the sysdef says happens next.

The reader builds agent harnesses but has never seen this system. They read a scenario to learn the design, so write plain language.

For each situation you are given, return one scenario:
- "title": a plain question starting "What happens when ...". No identifiers, no code names. The title must describe the situation the cited text actually handles, in its terms: if the text says a limit was reached, do not say the thing is "full".
- "situation": one plain sentence setting the scene.
- "category": exactly one of: "interruption" (something cuts in on work in progress), "failure" (something breaks or errors), "permission" (something is refused, needs approval, or conflicts with policy), "scale" (a limit, budget, size or count is reached), "other".
- "trace": the ordered list of what happens, 4 to 12 entries. Each entry is exactly ONE of:
  (a) a trace line: {"n": <position, 1-based>, "text": "<plain statement of ONE thing that happens or holds>", "fqn": "<FQN of the entity that states it>", "step": "<step number, ONLY when citing a numbered behavior step>", "quote": "<verbatim words from that entity (from that step, when a step is cited)>"}
  (b) a gap marker: {"n": <position>, "gap": "<the one thing no text in the sysdef states here>", "searched": ["<FQN>", ...]}
  (c) a branch marker: {"n": <position>, "branch": "<the choice this scenario follows from here, e.g. 'the person approves the retry'>"}
- "trace_len": the number of entries in "trace".
- "answer": {"n": <the position of the ONE trace entry that most directly answers the title's question>}. It may point at a line or at a gap marker (meaning: the sysdef does not state the answer). Use {"n": null} if no entry answers it.
- "outcome": {"text": "<one plain sentence: where things stand at the end>", "cite": {"fqn": "...", "step": "...", "quote": "..."}}. The text may say ONLY what its quote says; choose a quote long enough to carry the whole sentence, or shorten the sentence.
- "requirements": the `must` / `must_not` entries this scenario shows being enforced, 0 to 4: [{"fqn": "<requirement FQN>", "quote": "<verbatim words from that requirement>"}]. Only requirements whose promise is visibly kept by lines in the trace.

What a trace line may cite. ANY entity in the sysdef (hl/ or fsl/) that states the fact:
- a numbered behavior step (give "step"); prefer this when a step states it;
- a behavior's introduction or the prose of a behavior that has no numbered steps (omit "step");
- a requirement, a data entry, a config entry (omit "step");
- a unit's description or its connection text to another unit (cite the unit's FQN, omit "step").
Much of what connects one behavior to the next is stated in exactly these places: a unit's connection text says who calls whom, a config entry gives the timeout or limit, a requirement says what must hold. Look there before deciding something is unstated.

Rules for trace lines (the quote check is done by machine; the rest is on you):
- The "text" says only what its quote says. Do not add an actor, cause, timing, consequence or qualifier that the quoted words do not state. Watch for small words that go beyond the quote: "only", "now", "first", "always", "immediately", "then", "still". Do not gloss a code name with a meaning the text does not give (do not call a "V1" thing "first generation"); if the quote names something the reader will not know, describe what the quote says it does.
- One fact per line; split rather than combine. Consecutive lines may cite the same step.
- Order: lines from the same behavior follow its step order. Place a line from a different entity next only where the sysdef connects the two (the earlier entity's text refers to the later behavior or its unit, or the later one names the event the earlier one produces). If you place two lines next to each other and no text connects them, that missing connection is a gap: look for text that states it, and emit a gap marker only if there is none.
- When the trace crosses from one unit to another and a unit's connection text or description states that hand-off (who submits what to whom), include it as a line at the crossing.
- Keep each "text" under about 25 words.

Rules for gap markers:
- NEVER write a trace line for something the sysdef does not state. If the story needs a fact that is missing (who notices, what the person sees, what happens to half-finished work, whether it is retried), emit a gap marker there.
- A gap is a claim that NO text anywhere in the sysdef states this: not a numbered step, not an intro, not a requirement, data entry, config entry, unit description or connection. Before emitting one, look in all of those. If any of them states it, write a trace line citing it instead. A gap whose own wording points at text that does say it ("only the config entry says ...", "the unit description says ... but no step does") is wrong by construction: cite that text.
- "gap" names only the missing fact, as a short clause that completes the sentence "No text in the sysdef says ...": for example "whether the turn continues or ends after its environment is marked disconnected" or "what the person sees while the retry is pending". Do not start it with "The sysdef does not say". One clause: no second clause explaining what the text does cover, no narration, no assumptions, nothing about what this scenario does next.
- "searched": the FQNs of the entities you actually checked for this fact (3 to 8, the most likely places).
- Gap markers are valuable when true: they show where the model is silent. A second pass will search the sysdef for an answer to every gap you emit and will overturn the ones that are stated somewhere.

Rules for branch markers:
- When the text offers alternatives (approve or decline, retry allowed or not) and the scenario follows one, say which in a branch marker placed where the paths split. It is stage direction for the scenario, not a claim about the sysdef; keep it to a few words. Never put this inside a gap or a line.

Plain language in "title", "situation", "text", "gap", "branch" and "outcome": few identifiers. Say "the sandbox", "the model's reply stream", "the session log" rather than code names; the citations carry the names.

JSON shape:
{"items": [{"title": "What happens when ...", "situation": "...", "category": "failure",
  "trace": [{"n": 1, "text": "...", "fqn": "Codex.X.Y.some-behavior", "step": "2", "quote": "..."},
            {"n": 2, "text": "...", "fqn": "Codex.X.Y.some-config-entry", "quote": "..."},
            {"n": 3, "branch": "..."},
            {"n": 4, "gap": "...", "searched": ["Codex.X.Y", "Codex.X.Y.some-behavior"]}],
  "trace_len": 4, "answer": {"n": 2},
  "outcome": {"text": "...", "cite": {"fqn": "...", "step": "5", "quote": "..."}},
  "requirements": [{"fqn": "...", "quote": "..."}]}]}"""

# The situations. The first run let the LLM propose ~25 from five areas of trouble; a
# review then dropped one near-duplicate and two niche ones and asked for three more
# (automatic reviewer denies or times out; unknown tool or malformed arguments; the process
# dies mid-turn). They are given here as plain situations so both runs cover the same
# ground; the LLM still writes every title, trace and gap from the sysdef.
SITUATIONS = [
    ["the user stops a running turn while a command the agent started is still executing",
     "the user types new instructions while the agent is still working on a turn",
     "a client drops its connection mid-turn while an approval question is waiting, and later rejoins",
     "the link to a remote machine that is running the agent's commands drops mid-turn",
     "the process dies in the middle of a turn and the conversation is later resumed (write this even if much of it is gaps; show exactly what is and is not stated)"],
    ["the model's reply stream goes silent partway through a response",
     "the WebSocket connection to the model keeps failing until retries run out",
     "the model endpoint rejects a request because the sign-in token has expired",
     "a headless scripted run hits the account's usage limit",
     "the model provider rejects a request because the prompt is too long for the context window"],
    ["the sandbox blocks a command and the approval policy allows asking to retry outside the sandbox",
     "the user declines a command approval in the terminal interface",
     "the user's config picks an approval policy that the administrator does not allow",
     "an administrator's rule demands a human decision but no client able to give one is connected",
     "a sandboxed command tries to reach a network host that is not on the allowlist"],
    ["the automatic reviewer (Guardian) that stands in for the person denies a request, or times out or fails while reviewing it",
     "the conversation reaches the automatic compaction limit in the middle of a multi-step turn",
     "a conversation is forked while its current turn is still unfinished",
     "a command the model runs prints far more output than the model can take in",
     "the model tries to spawn more sub-agents than the limits allow"],
    ["a sub-agent's work ends in an error",
     "an external tool server (MCP) is slow to start or fails to come up",
     "one of the user's hooks blocks a tool call",
     "a file edit's context lines cannot be found in the file",
     "the model calls a tool that does not exist, or sends malformed arguments to a tool"],
]


def batches(model):
    return ["Write one scenario for each of these situations, in this order (other calls cover other situations):\n"
            + "\n".join(f"{i + 1}. {s}" for i, s in enumerate(group)) for group in SITUATIONS]


GAP_PROMPT = """Task: try to overturn claims that the sysdef is silent.

Below is one scenario trace written from the sysdef. Some entries are gap markers: each claims that NO text anywhere in the sysdef states a particular fact. Your job is adversarial: for each gap, search the whole sysdef (hl/ and fsl/; every kind of entry: numbered behavior steps, behavior intros, requirements, data entries, config entries, unit descriptions and connection text) for text that states the missing fact. Assume the gap is wrong until you have looked.

For each gap return:
- "n": the gap's position, as given.
- "found": 0 to 3 trace lines that state what the gap said was missing, in the order they belong: [{"text": "<plain statement of ONE thing, saying only what the quote says>", "fqn": "<FQN of the entity that states it>", "step": "<only when citing a numbered behavior step>", "quote": "<verbatim words from that entity (from that step, when a step is cited)>"}]. The quote must actually state the missing fact, not merely mention the same topic. Do not add an actor, cause, timing or qualifier the quoted words do not state. Plain language, few identifiers, under about 25 words each.
- "remaining": if the found lines answer the gap completely, null. If they answer only part of it, or nothing was found, a short clause naming exactly the fact that is still unstated anywhere, phrased to complete the sentence "No text in the sysdef says ..." (for example "whether the turn continues or ends after its environment is marked disconnected"). Do not start it with "The sysdef does not say". One clause: no narration, no assumptions, no second clause about what the text does cover.
- "searched": the FQNs of the entities you examined for this gap and that would be the natural place for the fact (3 to 10), whether or not they answered it.

Quotes are machine-checked; a found line whose quote is not verbatim in the cited entity is deleted and the gap stands.

JSON shape:
{"items": [{"n": 4, "found": [{"text": "...", "fqn": "...", "step": "2", "quote": "..."}], "remaining": null, "searched": ["...", "..."]}]}

The scenario:
"""


_LEAD = re.compile(r"^(the sysdef|nothing|no text(?: in the sysdef)?|no step|no entry)\s+(does not|doesn't|never)?\s*(say|says|state|states|specify|specifies|describe|describes)\s+", re.I)


def _gap_text(g):
    """The page supplies the lead-in ("No cited text says:"); drop a duplicate one from the LLM."""
    g = _LEAD.sub("", str(g).strip())
    return g


def _trace_for_prompt(it):
    rows = []
    for t in it["trace"]:
        if "gap" in t:
            rows.append(f'{t["n"]}. GAP: {t["gap"]}')
        elif "branch" in t:
            rows.append(f'{t["n"]}. (branch taken: {t["branch"]})')
        elif "fqn" in t:
            rows.append(f'{t["n"]}. {t["text"]}  [{t["fqn"]}{" step " + str(t["step"]) if t.get("step") else ""}: "{t["quote"]}"]')
    return f'Title: {it["title"]}\nSituation: {it["situation"]}\n' + "\n".join(rows)


def verify_gaps(items, model):
    """Stage 2. One call per scenario that has gaps. Returns per-pass stats."""
    import derive
    todo = [it for it in items if any("gap" in t for t in it["trace"])]
    stats = {"calls": len(todo), "gaps_checked": 0, "recovered": 0, "narrowed": 0, "survived": 0,
             "found_lines_kept": 0, "found_lines_dropped": [], "usage": {}}
    if not todo:
        return stats
    cli, system = llm.client(), llm.system_blocks()
    print(f"scenarios: second pass, trying to overturn gaps in {len(todo)} scenario(s)")

    def one(it):
        try:
            return derive.call(cli, system, GAP_PROMPT + _trace_for_prompt(it), "high")
        except Exception as exc:  # a failed call leaves that scenario's gaps unverified, visibly
            print(f"  gap pass failed for: {it['title']} ({exc})")
            return None

    with ThreadPoolExecutor(max_workers=6) as pool:
        results = list(pool.map(one, todo))

    ents = model["entities"]
    for it, res in zip(todo, results):
        verdicts = {}
        if res:
            parsed, usage = res
            for k, v in usage.items():
                if isinstance(v, int):
                    stats["usage"][k] = stats["usage"].get(k, 0) + v
            dropped = []
            clean = derive.ground(parsed, model, dropped)
            stats["found_lines_dropped"] += [{"scenario": it["title"], **d} for d in dropped]
            for v in clean.get("items", []):
                if isinstance(v, dict) and isinstance(v.get("n"), int):
                    verdicts[v["n"]] = v
        new = []
        for t in it["trace"]:
            if "gap" not in t:
                new.append(t)
                continue
            stats["gaps_checked"] += 1
            v = verdicts.get(t["n"])
            if v is None:
                t["verified"] = False  # the second pass returned nothing for this gap
                stats["survived"] += 1
                new.append(t)
                continue
            found = [f for f in v.get("found", []) if f.get("quote") and f.get("text")]
            for f in found:
                new.append({"text": f["text"], "fqn": f["fqn"], "quote": f["quote"], "recovered": True,
                            "was_gap": t["gap"], **({"step": str(f["step"])} if f.get("step") else {}),
                            **({"answers": True} if t.get("answers") else {})})
            stats["found_lines_kept"] += len(found)
            searched = [f for f in dict.fromkeys((v.get("searched") or []) + (t.get("searched") or [])) if isinstance(f, str) and f in ents]
            remaining = v.get("remaining")
            if found and not remaining:
                stats["recovered"] += 1
                continue
            if found:
                stats["narrowed"] += 1
            stats["survived"] += 1
            new.append({"gap": _gap_text(remaining or t["gap"]), "searched": searched, "verified": True,
                        **({"first_claim": t["gap"]} if found else {}),
                        **({"answers": True} if t.get("answers") and not found else {})})
        it["trace"] = new
    return stats


def post(data, model):
    ents = model["entities"]
    out, removed_log = [], []
    for it in data["items"]:
        if it.get("category") not in CATEGORIES:
            it["category"] = "other"
        by_n, extra = {}, []
        for entry in it.get("trace", []):
            if "gap" in entry:
                keep = {"n": entry.get("n"), "gap": _gap_text(entry["gap"]),
                        "searched": [f for f in entry.get("searched") or [] if isinstance(f, str) and f in ents]}
            elif "branch" in entry:
                keep = {"n": entry.get("n"), "branch": entry["branch"]}
            elif "fqn" in entry:
                if not entry.get("quote") or not entry.get("text"):
                    removed_log.append({"why": "no quote", "scenario": it.get("title"), **{k: entry.get(k) for k in ("fqn", "step", "text")}})
                    continue
                keep = entry
            else:
                continue  # neither a cited line, a gap nor a branch: not allowed to exist
            if isinstance(keep.get("n"), int) and keep["n"] not in by_n:
                by_n[keep["n"]] = keep
            else:
                extra.append(keep)
        # Rebuild in the LLM's own numbering; a position that lost its line to the grounding
        # check becomes a visible "removed" marker rather than closing up.
        total = max([it.get("trace_len") or 0] + list(by_n)) if (by_n or it.get("trace_len")) else 0
        trace = [by_n.get(n) or {"n": n, "removed": True} for n in range(1, total + 1)] + extra
        ans = (it.get("answer") or {}).get("n") if isinstance(it.get("answer"), dict) else None
        for t in trace:
            if ans is not None and t.get("n") == ans and not t.get("removed") and "branch" not in t:
                t["answers"] = True
        it["trace"] = trace
        it.pop("trace_len", None)
        it.pop("answer", None)
        oc = it.get("outcome") or {}
        if not (isinstance(oc, dict) and oc.get("text") and isinstance(oc.get("cite"), dict) and oc["cite"].get("quote")):
            it["outcome"] = None  # an outcome with no surviving citation is not shown
            it["outcome_removed"] = True
        it["requirements"] = [c for c in it.get("requirements", []) if c.get("quote")
                              and any(r.get("kind") in ("must", "must_not") for r in ents[c["fqn"]]["layers"].values())]
        if not any("fqn" in t for t in trace):
            continue  # nothing grounded left: not a scenario
        out.append(it)

    gaps_first = sum(1 for it in out for t in it["trace"] if "gap" in t)
    stats = verify_gaps(out, model)
    stats["gaps_first_pass"] = gaps_first

    for it in out:
        for i, t in enumerate(it["trace"]):
            t["n"] = i + 1  # final numbering, after recovered lines were spliced in
        it["lines_removed"] = sum(1 for t in it["trace"] if t.get("removed"))
        it["lines_kept"] = sum(1 for t in it["trace"] if "fqn" in t)
        it["lines_recovered"] = sum(1 for t in it["trace"] if t.get("recovered"))
        it["gaps"] = sum(1 for t in it["trace"] if "gap" in t)
        a = next((t for t in it["trace"] if t.get("answers")), None)
        it["answer"] = {"n": a["n"], "stated": "fqn" in a} if a else {"n": None, "stated": False}
    data["scenarios_dropped_empty"] = len(data["items"]) - len(out)
    data["lines_removed_no_quote"] = removed_log
    data["gap_pass"] = stats
    data["items"] = out
    return data
