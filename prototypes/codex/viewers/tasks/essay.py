"""P10: a guided tour of the sysdef, written by an LLM, every sentence anchored to quotes.

Shape of the run:
  1. derive.py makes ONE call with PROMPT below: the outline (chapter order, titles,
     one-sentence argument each). Order and titles come from the material, not the tree.
  2. `post` then writes the chapters IN SEQUENCE, one call each, passing every chapter
     the full text of the chapters before it, so the essay builds instead of repeating.
     (derive.py's own batches run in parallel, which cannot do that.)
  3. `post` grounds each sentence itself with derive.ground: a sentence that declared
     citations and lost all of them is removed ({"gap": true} is left in its place);
     a sentence that never had a citation is a connective and is counted separately.

Outline and chapters are cached in derived/essay.cache.json, keyed by sysdef hash and
prompt text, so a crash or a re-run does not pay for finished chapters again.
"""
import hashlib
import json
import sys
from pathlib import Path

HERE = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(HERE))
CACHE = HERE / "derived" / "essay.cache.json"
MIN_QUOTE_WORDS = 4      # a shorter quote is a fragment, not a clause that carries a claim
MAX_UNITS = 16           # per chapter, so no chapter is asked to cover everything

PROMPT = f"""Task: plan a guided tour of this system for a newcomer. Do not write it yet.

The reader builds agent harnesses for a living and has never seen this system. They care most about how the agent actually works: the loop, what the model is shown, the tools, and how actions are kept safe. The sysdef is a tree, which is a poor reading order. Plan an essay ordered for UNDERSTANDING, so that each chapter relies only on ideas earlier chapters introduced.

Use about this order, adjusting titles and boundaries to the material: what the system is and what it promises; the engine loop; what the model sees and how it is kept; tools and where they run; deciding what may happen (safety); extensions and sub-agents; models and identity; configuration and administrator policy; the service and its protocol; the clients. 9 to 11 chapters.

Rules:
- "title": short and plain (no identifiers, no subtitle, no hype).
- "argument": ONE sentence stating the single point the chapter argues: a claim about why this part of the system is designed the way it is, which the chapter's paragraphs then support. Not a list of contents.
- "topic": 2-3 plain sentences: what the chapter explains, and what it leaves to which other chapter.
- "covers": FQNs of the UNITS (not requirements or behaviors) the chapter draws on. At most {MAX_UNITS} units per chapter: split a chapter rather than overload it. Every top-level subsystem belongs to some chapter.
- "must_include": things this chapter must give real weight to. Place each of these in exactly one chapter: which tools the model actually has; how tool output is truncated before the model sees it; sub-agents (more than one paragraph); and, in the safety chapter, a two-sentence introduction of administrator policy and of project trust, since their own chapter comes later.

JSON shape:
{{"items": [], "chapters": [{{"n": 1, "title": "...", "argument": "...", "topic": "...", "covers": ["<unit FQN>"], "must_include": ["..."]}}]}}"""

CHAPTER_PROMPT = """Task: write ONE chapter of an essay that tours this system. A newcomer reads the essay front to back instead of reading the tree. Earlier chapters are given below; the reader has just read them.

The reader builds agent harnesses and has never seen this system. Smart, impatient, knows none of its vocabulary.

Make it an essay, not a digest:
- The chapter makes ONE argument (given below). State it in the first paragraph in your own plain words. Every later paragraph advances it. If a fact does not serve the argument, leave it out: the reader can open the tree.
- Paragraphs build on each other. Paragraph N may rely on paragraph N-1 and say so ("that queue", "the same rule"). Vary paragraph length. No fixed paragraph count.
- At most three sentences of mechanism in a paragraph. If you cannot say, from the sysdef, what would break or what is guaranteed because of a mechanism, cut the mechanism.
- Do not re-explain an idea an earlier chapter explained: refer back to it in a clause. A reminder of an earlier term may be given at most once in this chapter.
- 600 to 900 words. Hard cap 900: if over, cut ideas, not words.
- Plain, direct prose like a good engineering blog post. No hype, no rhetorical questions, no "in this chapter", no closing summary. No bullet lists, headings or markdown.
- Almost no identifiers in the body: no file paths, code names, crate names, FQNs, backticks, config keys, event or method names. Leave out buffer sizes, timeouts and library names unless the detail IS the point. The citations carry the names.

Terms:
- Every term of this system is defined in plain words in the sentence where it first appears, and is not used before that. A term defined in an earlier chapter may be used (see the reminder rule).
- When a later paragraph will need a thing's name (for example the names of the approval policy values), the paragraph that introduces the thing gives the name.
- Do not gloss a name, flag or value whose meaning the sysdef does not give: either the sysdef explains it and you quote that, or you leave it out.
- Words a previous draft used without defining, as examples of what to avoid: "steer", "hook", "requirements", "managed", "granular variant", "escalated retry", "developer-role", "world state", "projection".

Grounding, sentence by sentence (machine-checked):
- Output each paragraph as a list of sentences. Every sentence that makes a claim about the system carries its OWN citations: 1 to 3 of {"fqn", "quote"}, optionally with "step".
- A quote is a whole clause or sentence, copied character for character from that entity's own text, that carries the sentence's claim by itself. No fragments ("then hard-abort it." is a fragment). If the claim needs two clauses, cite both.
- A sentence with no citation must be a pure connective or signpost and must contain NO fact about the system ("The second promise is about control."). It gets "cites": [].
- Never state a reason, motivation, purpose, frequency ("most", "usually", "rarely") or ordering that the sysdef does not state. When the sysdef gives a reason ("so that", "because", a requirement under must / must_not), use it and quote it. When it gives none, describe what the design guarantees; do not invent why, and do not write what "would" happen without it.
- Carry every condition and qualifier the cited text attaches to a claim: which policy or mode it applies under, "only when", "unless", version or platform limits, "experimental". A claim stated more broadly than its quote is an error.
- Cite the most specific entity: a requirement or behavior by its own FQN, not its unit. Prefer the detailed layer (fsl). Add "step" (the step number as written, e.g. "3" or "4b") only when the quote lies entirely inside that one step of a behavior; otherwise omit "step".
- No outside knowledge. A sentence whose citations all fail the check is deleted.

JSON shape:
{"items": [{"n": <chapter number>, "paragraphs": [{"sentences": [{"text": "<one sentence>", "cites": [{"fqn": "<FQN>", "quote": "<verbatim clause>"}]}]}]}]}"""


def _key(*parts):
    return hashlib.sha256("\x00".join(parts).encode()).hexdigest()[:16]


def _cache():
    return json.loads(CACHE.read_text()) if CACHE.exists() else {}


def _save(c):
    CACHE.parent.mkdir(exist_ok=True)
    CACHE.write_text(json.dumps(c, ensure_ascii=False, indent=1))


def _ground_chapter(raw, model, ground, dropped):
    """Sentence-level version of derive.py's "drop what lost all its citations"."""
    paras, stats = [], {"sentences": 0, "cited": 0, "connective": 0, "dropped": 0}
    for p in raw.get("paragraphs", []):
        out = []
        for s in (p.get("sentences") or []) if isinstance(p, dict) else []:
            if not (isinstance(s, dict) and isinstance(s.get("text"), str) and s["text"].strip()):
                continue
            declared = [c for c in (s.get("cites") or []) if isinstance(c, dict) and c.get("fqn")]
            ok = []
            for c in declared:
                c = {k: c[k] for k in ("fqn", "step", "quote") if c.get(k) not in (None, "")}
                if len(str(c.get("quote", "")).split()) < MIN_QUOTE_WORDS:
                    dropped.append({"why": f"quote shorter than {MIN_QUOTE_WORDS} words", **c})
                    continue
                g = ground(c, model, dropped)
                if g:
                    ok.append(g)
            if declared and not ok:
                stats["dropped"] += 1
                out.append({"gap": True})          # every citation failed: the sentence goes
                continue
            stats["sentences"] += 1
            stats["cited" if ok else "connective"] += 1
            out.append({"text": s["text"].strip(), "cites": ok[:3]})
        if any("text" in s for s in out):
            paras.append({"sentences": out})
    return paras, stats


def _plain(ch):
    return "\n\n".join(" ".join(s["text"] for s in p["sentences"] if "text" in s) for p in ch["paragraphs"])


def post(data, model):
    import llm
    from derive import call, ground
    src, ents = model["meta"]["source_hash"], model["entities"]
    cache = _cache()

    # Outline: reuse the cached one for this sysdef + prompt, so cached chapters stay valid.
    ok = _key(src, PROMPT)
    if ok not in cache:
        cache[ok] = data.get("chapters") or []
        _save(cache)
    outline = []
    for i, c in enumerate(cache[ok], 1):
        covers = [f for f in c.get("covers", []) if ents.get(f, {}).get("kind") == "unit"][:MAX_UNITS]
        outline.append({"n": i, "title": c["title"], "argument": c.get("argument", ""), "topic": c.get("topic", ""),
                        "covers": covers, "must_include": c.get("must_include", [])})
    plan = "\n".join(f"{c['n']}. {c['title']} — argues: {c['argument']} Scope: {c['topic']}" for c in outline)

    cli, system = llm.client(), llm.system_blocks()
    chapters, dropped, usage = [], [], {}
    tot = {"sentences": 0, "cited": 0, "connective": 0, "dropped": 0}
    for c in outline:
        before = "\n\n".join(f"## {x['n']}. {x['title']}\n\n{_plain(x)}" for x in chapters) or "(none: this is the first chapter)"
        prompt = (CHAPTER_PROMPT + f"\n\nThe essay's plan (write ONLY chapter {c['n']}):\n{plan}\n\n"
                  f"Chapter {c['n']}: \"{c['title']}\"\nIts one argument: {c['argument']}\nScope: {c['topic']}\n"
                  f"Units to draw on (and their requirements, behaviors, data and config): {', '.join(c['covers'])}\n"
                  + (f"Must be given real weight here: {'; '.join(c['must_include'])}\n" if c["must_include"] else "")
                  + f"Use n = {c['n']}.\n\n=== The chapters before this one, as the reader has read them ===\n{before}")
        k = _key(src, prompt)
        if k not in cache:
            print(f"  writing chapter {c['n']}: {c['title']}", flush=True)
            parsed, u = call(cli, system, prompt, "high")
            cache[k] = {"raw": (parsed.get("items") or [{}])[0], "usage": {a: b for a, b in u.items() if isinstance(b, int)}}
            _save(cache)
        for a, b in cache[k]["usage"].items():
            usage[a] = usage.get(a, 0) + b
        paras, st = _ground_chapter(cache[k]["raw"], model, ground, dropped)
        for a in tot:
            tot[a] += st[a]
        ch = {"n": c["n"], "title": c["title"], "argument": c["argument"], "paragraphs": paras, **st}
        ch["words"] = len(_plain(ch).split())
        chapters.append(ch)

    data.pop("chapters", None)
    data["items"] = [c for c in chapters if c["paragraphs"]]
    data["sentences_kept"] = tot["sentences"]
    data["sentences_cited"] = tot["cited"]
    data["sentences_connective"] = tot["connective"]
    data["sentences_dropped"] = tot["dropped"]
    data["citations_kept"] = sum(len(s.get("cites", [])) for c in chapters for p in c["paragraphs"] for s in p["sentences"])
    data["citations_dropped"] = dropped
    data["chapter_usage"] = usage
    return data
