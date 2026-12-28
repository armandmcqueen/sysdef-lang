"""P6: organize the sysdef by the recurring problems an agent harness faces.

Two stages, because the problem list has to exist before cards can be filled in
parallel: `batches()` makes one LLM call that proposes the list (saved to
derived/problems.list.json, reused while the sysdef is unchanged; delete the file
to re-propose), then each derive call fills a few cards.

Grounding: a card's mechanism is produced under the key "cites", so derive.py
drops any card whose mechanism citations all fail the quote check. `post()` then
renames it to "mechanism" and applies two mechanical filters on top of the quote
check: a "reason" quote must contain a reason word, an "alternative" quote must
contain a rejection/replacement word. The matched word is stored and shown.
"""
import json
import re
import sys
from pathlib import Path

HERE = Path(__file__).resolve().parent.parent
LIST_FILE = HERE / "derived" / "problems.list.json"
PER_CALL = 4

LIST_PROMPT = """Task: list the recurring problems that any agent harness has to solve, for which THIS sysdef describes an answer.

A "problem" is a design problem every builder of an LLM agent harness meets, whatever system they build (for example: input arrives while the agent is working; the conversation outgrows the context window; a tool call might be dangerous; the user interrupts; a session must survive a restart; a model request fails mid-stream; work is delegated to sub-agents; third parties extend the tool set). Name each one in general, system-neutral words that a harness builder would search by. Do NOT use this system's names or identifiers in the name or the statement.

Produce about 30 problems. Include only problems for which the sysdef actually describes a mechanism (behaviors, data, config, requirements). Cover the whole sysdef, not only the core loop: walk every subsystem and ask which general harness problem its units answer. Make them distinct: no two problems should be answered by the same mechanism. Prefer problems any harness has over ones specific to this product; merge or drop the most product-specific ones to stay near 30.

Check each of these areas and include a problem for it where the sysdef describes a mechanism: running several tool calls at once and starting tools while the model is still streaming; letting the model edit files safely; talking to different model providers through one interface; reviewing code in a dedicated mode; letting the model write code that calls tools; packaging extensions as plugins; observing what the agent did (logs, traces, analytics); accounting for token use and rate limits.

Name the PROBLEM, not the rule that solves it. "Every tool call gets exactly one result" is a rule; the problem is what goes wrong without it (for example "A tool call fails, is cancelled or is malformed").

For each give:
- "id": a short kebab-case slug.
- "name": the general name, a short phrase (max ~9 words).
- "statement": ONE plain sentence stating the problem in general terms.
- "aliases": 2 to 4 other short phrasings a harness builder might type when searching for this problem (for example "retries", "crash recovery", "malformed tool call"). General words only, no names from this system.
- "where": 3 to 8 FQN strings of the entities in the sysdef that answer it (a hint for a later pass; plain strings).

JSON shape:
{"problems": [{"id": "...", "name": "...", "statement": "...", "aliases": ["...", "..."], "where": ["Codex....", "..."]}]}"""

PROMPT = """Task: write "problem cards". Each card takes one recurring problem that every agent harness faces and reports what THIS sysdef says the system does about it.

For each problem listed at the end, return one item:
- "id", "problem": {"name", "statement"}: copy them unchanged from the list.
- "answer": ONE plain paragraph (3 to 6 sentences) on what the system does about this problem. Plain words, very few identifiers. Every statement in it must be supported by one of the quotes in "cites". Do not explain why; say what happens. Qualifiers are part of the truth: when the cited text limits a statement to a version (V1/V2/V3), a feature flag, a mode, a provider, a platform or a condition, the answer must carry that qualifier ("in V2 and V3 ...", "when the feature is on ..."); never state such a thing as how the system works in general. When the sysdef describes several paths (for example a local and a remote one) say so, and say which one a statement describes.
- "cites": the mechanism. 3 to 8 citations to the behaviors (with "step" when it is one numbered step), data entries, config entries or requirements that implement the answer. Each: {"fqn", "step"?, "quote", "role"}. "quote" is verbatim from the cited entity; when a step is given the quote must come from inside that step (this is machine-checked). Do not end a quote just before a qualifier or exception that changes its meaning: include it. "role" is a few plain words on what this piece contributes. Order them so they read as an explanation. Prefer FSL entities, and the most specific entity.
- "reasons": ONLY where the sysdef itself states a reason for doing it this way. Each: {"fqn", "quote"}. "quote" is the complete verbatim sentence or clause that gives the reason, and it must contain the reason word itself ("because", "since", "so that", "..., so <something happens>", "to keep", "to avoid", "to prevent", "to ensure"). Do not use "..." inside these quotes. A sentence that merely describes what happens is NOT a reason. A reason you can infer but the text does not state is NOT a reason. The reason must explain a piece of THIS card's mechanism, not something merely nearby. If the text states none for this problem, return []. An empty list is a correct and expected answer for many cards.
- "alternatives": ONLY where the sysdef itself names an alternative that was rejected or replaced for this problem. Each: {"fqn", "quote"}. "quote" is the complete verbatim sentence or clause and must contain the wording that marks it ("rather than", "instead of", "no longer", "legacy", "deprecated", "replaces", "replaced", "alias"). Do not use "..." inside these quotes. The quote must show a design choice about this problem (what is done versus what is not done, or an older form that was superseded); an incidental "instead of" that is not a choice about this problem does not count. Do not name alternatives from your own knowledge. If the text names none, return [].
- "invariants": up to 5 citations {"fqn", "quote"} to `must` / `must_not` requirement entries that constrain this problem's answer.
- "not_explained": a list of short plain strings. Re-read the problem statement: for each thing it asks for that the sysdef gives NO mechanism for (so your answer could not cover it), add one string naming that thing, in the form "The sysdef does not say how ...". Only genuine absences after you have searched the whole sysdef; [] when the answer covers the statement.

The reader will check every quote against the source. Never invent a reason or an alternative: when the text has none, the empty list is the right answer.

JSON shape:
{"items": [{"id": "...", "problem": {"name": "...", "statement": "..."}, "answer": "...",
  "cites": [{"fqn": "...", "step": "3", "quote": "...", "role": "..."}],
  "reasons": [{"fqn": "...", "quote": "..."}],
  "alternatives": [{"fqn": "...", "quote": "..."}],
  "invariants": [{"fqn": "...", "quote": "..."}],
  "not_explained": ["..."]}]}"""

# Mechanical filters applied after the quote check. The page shows the matched word.
REASON_RE = re.compile(
    r"\b(because|since|so that|so\b(?! far| much| many| long| on\b| forth|-called)|"
    r"to keep|to avoid|to prevent|to ensure|in order to|this keeps|which keeps|this lets|which lets|this prevents|which prevents)",
    re.I)
ALT_RE = re.compile(
    r"\b(rather than|instead of|no longer|legacy|deprecated|replac(?:es|ed|ing)|alias(?:es)?|previously|superseded)\b", re.I)


def propose(model):
    """The first stage: one LLM call for the problem list. Cached per sysdef version."""
    if LIST_FILE.exists():
        cached = json.loads(LIST_FILE.read_text())
        if cached.get("source_hash") == model["meta"]["source_hash"]:
            return cached["problems"]
    sys.path.insert(0, str(HERE))
    import derive
    import llm
    print("problems: proposing the problem list (1 extra call)")
    parsed, usage = derive.call(llm.client(), llm.system_blocks(), LIST_PROMPT, "high")
    seen, problems = set(), []
    for p in parsed.get("problems", []):
        if p.get("id") and p.get("name") and p.get("statement") and p["id"] not in seen:
            seen.add(p["id"])
            p["where"] = [f for f in p.get("where", []) if f in model["entities"]]
            problems.append(p)
    LIST_FILE.parent.mkdir(exist_ok=True)
    LIST_FILE.write_text(json.dumps({"source_hash": model["meta"]["source_hash"], "model": llm.MODEL, "usage": usage, "problems": problems}, ensure_ascii=False, indent=1))
    return problems


def batches(model):
    problems = propose(model)
    out = []
    for i in range(0, len(problems), PER_CALL):
        out.append("Problems to write cards for in this call (\"where\" is only a hint; verify and extend it yourself):\n"
                   + json.dumps(problems[i:i + PER_CALL], ensure_ascii=False, indent=1))
    return out


def post(data, model):
    ents = model["entities"]
    listed = {p["id"]: p for p in json.loads(LIST_FILE.read_text())["problems"]}
    order = list(listed)
    removed = {"reason_no_marker": [], "alternative_no_marker": [], "elided": 0, "not_a_requirement": 0}

    def marked(cites, rx, bucket):
        keep = []
        for c in cites or []:
            q = c.get("quote") or ""
            if not q:
                continue
            if "..." in q or "…" in q:
                removed["elided"] += 1
                continue
            m = rx.search(q)
            if not m:
                removed[bucket].append({"fqn": c["fqn"], "quote": q})
                continue
            c["marker"] = m.group(0)
            c.pop("plain", None)
            keep.append(c)
        return keep

    out, seen = [], set()
    for it in data["items"]:
        pid = it.get("id")
        if pid not in listed or pid in seen:
            continue
        seen.add(pid)
        # The name and statement come from the list, not from the card call, so they cannot drift.
        it["problem"] = {"name": listed[pid]["name"], "statement": listed[pid]["statement"]}
        it["aliases"] = [a for a in listed[pid].get("aliases", []) if isinstance(a, str)][:4]
        it["not_explained"] = [x for x in it.get("not_explained") or [] if isinstance(x, str) and x.strip()]
        it["mechanism"] = [c for c in it.pop("cites", []) if c.get("quote")]
        if not it["mechanism"]:
            continue
        it["reasons"] = marked(it.get("reasons"), REASON_RE, "reason_no_marker")
        # A bare "so" can mark a consequence as well as a purpose: explicit reason words go first.
        it["reasons"].sort(key=lambda c: c["marker"].lower() == "so")
        it["alternatives"] = marked(it.get("alternatives"), ALT_RE, "alternative_no_marker")
        for c in it["alternatives"]:
            c["form"] = "chosen_over" if c["marker"].lower() in ("rather than", "instead of") else "superseded"
        inv = []
        for c in it.get("invariants") or []:
            kinds = {r["kind"] for r in ents[c["fqn"]]["layers"].values()}
            if c.get("quote") and kinds & {"must", "must_not"}:
                inv.append(c)
            else:
                removed["not_a_requirement"] += 1
        it["invariants"] = inv
        out.append(it)
    out.sort(key=lambda it: order.index(it["id"]))
    data["items"] = out
    data["proposed"] = len(listed)
    data["with_reason"] = sum(1 for it in out if it["reasons"])
    data["with_alternative"] = sum(1 for it in out if it["alternatives"])
    data["filtered"] = removed
    data["markers"] = {"reason": REASON_RE.pattern, "alternative": ALT_RE.pattern}
    return data
