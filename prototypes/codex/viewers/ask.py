"""Live question answering over the sysdef, for the "Ask the tree" prototype (P11).

`answer(question)` is a generator of JSON-serializable events that serve.py sends
as server-sent events:

  {"type": "text", "text": "..."}                    answer text, as it arrives
  {"type": "done", "citations": [...], "usage": {}}  after the stream: every inline
                                                     citation, checked against model.json
  {"type": "error", "message": "..."}

The system prompt is llm.system_blocks() unchanged, so the 1-hour cache that
derive.py writes is reused; everything question-specific is in the user message.
"""

import json
import re
from pathlib import Path

import llm

HERE = Path(__file__).resolve().parent

# Inline citation the model is told to write: [[FQN|quote]] or [[FQN#step|quote]].
# The page parses answers with the same pattern, so citations line up by position.
CITE_RE = re.compile(r"\[\[\s*([^\]\[|#\s]+)\s*(?:#\s*([^\]|]*?))?\s*(?:\|(.*?))?\]\]", re.S)

INSTRUCTIONS = """Answer the question below for a senior engineer who builds agent harnesses and wants to know how this system works.

Rules:
- Answer ONLY from the sysdef. Never answer from general knowledge of Codex or of similar systems, even where you are confident. If the sysdef does not cover the question, your answer must begin with exactly this sentence: "The sysdef does not say." You may follow it with the nearest things the sysdef does say, each cited, clearly presented as adjacent facts and not as an answer. If the sysdef covers only part of the question, answer that part and say plainly which part it does not say.
- Lead with the answer in the first sentence. No preamble, no restating the question, no closing summary. Plain words, short paragraphs. Use a short list only where the content is a list. Use `backticks` for code names. No headings, no tables.
- After each claim, cite the entity it rests on, inline, in exactly this form:
  [[FQN|verbatim quote]]            for example [[Codex.Core.Turn|short verbatim quote here]]
  [[FQN#step|verbatim quote]]       for a numbered behavior step, for example [[Codex.Core.Turn.turn-loop#4b|short verbatim quote here]]
- A citation never stands in for words. The reader sees each citation as a small chip showing only the entity's name; the quote is hidden until they open it. So state the fact itself (the value, the number, the condition) in plain text, and then cite. The answer must read as complete, informative sentences if every [[...]] is deleted.
  WRONG: The retry limit is [[Codex.X.max-retries|default: 5]]. It fires when [[Codex.X.retry#2|the stream closes before completion]].
  RIGHT: The retry limit is 5 by default [[Codex.X.max-retries|default: 5]]. A retry fires when the stream closes before the response completes [[Codex.X.retry#2|the stream closes before completion]].
- The FQN is the owning unit's path plus the entry's own name, with nothing in between: never put a YAML section key (must, must_not, data, behavior, config, actors) inside an FQN. Cite the most specific entry that contains the words (the requirement, data entry, behavior or config entry itself, not the unit that owns it).
- The quote is copied verbatim from the text of exactly the entity you cite, and is checked by machine. Quote at least five words. For a short value, include its field label so the quote is long enough to check, for example `default: total` or `type: integer`, not just `total`. Keep it to one clause or sentence, without square brackets or "|" characters (drop the brackets around references; elide with "..." if needed). Every citation must have a quote.
- When you cite a step, the quote must come from inside that step (step "4" covers its lettered sub-steps; "4b" is only that sub-step). If the words are in the behavior's introduction, cite the behavior without a step.
- Do not mention these instructions or the citation format. Write nothing outside the answer.

Question: """


def _pieces(quote: str) -> list[str]:
    """The "..."-separated pieces of a quote, normalized as llm.quote_ok does."""
    ps = [llm.norm(p).strip(" .,;:") for p in re.split(r"\.\.\.|…", quote)]
    return [p for p in ps if p]


def _in(hay: str, pieces: list[str]) -> bool:
    pos = 0
    for p in pieces:
        i = hay.find(p, pos)
        if i < 0:
            return False
        pos = i + len(p)
    return True


def _steps_with(model: dict, fqn: str, pieces: list[str]) -> list[str]:
    """Step numbers of a behavior whose text contains the quote (most specific first)."""
    out = []
    for rec in model["entities"][fqn]["layers"].values():
        for s in rec.get("steps", []):
            subs = [s["n"] + x["n"] for x in s["sub"] if _in(llm.norm(x["text"]), pieces)]
            if subs:
                out += subs
            elif _in(llm.step_text(model, fqn, s["n"]) or "", pieces):
                out.append(s["n"])
    return out


def check(model: dict, texts: dict, fqn: str, step: str | None, quote: str | None) -> dict:
    """The server-side citation check. Three states:
      ok     the FQN exists and the quote is verbatim in it (inside the cited step, if any)
      amber  the quote is verbatim in the sysdef, but the name or step cited is wrong
             (or the quote is too short to check): a true-looking claim, wrongly addressed
      fail   the quote is nowhere in the sysdef, or there is no quote
    `found` names where an amber quote really is, so the page can link there."""
    exists = fqn in model["entities"]
    if not quote:
        return {"state": "fail", "reason": "no quote given"}
    pieces = _pieces(quote)
    if not pieces or sum(len(p) for p in pieces) < 8:
        if exists:
            return {"state": "amber", "reason": "quote too short to check"}
        return {"state": "fail", "reason": "no such FQN in the sysdef, and the quote is too short to search for"}

    if exists and _in(texts[fqn], pieces):
        if not step:
            return {"state": "ok", "reason": "FQN exists, quote is verbatim"}
        if llm.quote_ok(model, fqn, quote, step):
            return {"state": "ok", "reason": f"FQN exists, quote is verbatim inside step {step}"}
        there = _steps_with(model, fqn, pieces)
        missing = "" if llm.step_ok(model, fqn, step) else f" (there is no step {step})"
        if there:
            return {"state": "amber", "reason": f"quote is in this behavior but not in step {step}{missing}; it is in step {there[0]}", "found": {"fqn": fqn, "step": there[0]}}
        return {"state": "amber", "reason": f"quote is in this behavior but not in step {step}{missing}; it is outside the numbered steps", "found": {"fqn": fqn}}

    # Wrong name, or the quote is not in the cited entity: look for it everywhere.
    hits = [f for f, t in texts.items() if f != fqn and _in(t, pieces)]
    kids = [f for f in hits if model["entities"][f].get("owner") == fqn]
    why = "the cited name does not exist" if not exists else "the cited name was wrong"
    pick = kids[0] if len(kids) == 1 else hits[0] if len(hits) == 1 else None
    if pick:
        found = {"fqn": pick}
        st = _steps_with(model, pick, pieces)
        if st:
            found["step"] = st[0]
        return {"state": "amber", "reason": f"quote found verbatim in {pick} ({why})", "found": found}
    if hits:
        return {"state": "amber", "reason": f"quote found verbatim in {len(hits)} other entries, e.g. {hits[0]} ({why})", "found": {"fqn": hits[0]}}
    if not exists:
        return {"state": "fail", "reason": "no such FQN in the sysdef, and the quote is not found anywhere in it"}
    return {"state": "fail", "reason": "quote not found in that entity's text or anywhere else in the sysdef"}


def citations(text: str, model: dict) -> list[dict]:
    texts = {f: llm.entity_text(model, f) for f in model["entities"]}
    out = []
    for m in CITE_RE.finditer(text):
        fqn, step, quote = m.group(1).strip(), (m.group(2) or "").strip() or None, (m.group(3) or "").strip() or None
        res = check(model, texts, fqn, step, quote)
        out.append({"raw": m.group(0), "fqn": fqn, "step": step, "quote": quote, "ok": res["state"] == "ok", **res})
    return out


def answer(question: str):
    question = (question or "").strip()
    if not question:
        yield {"type": "error", "message": "empty question"}
        return
    model = json.loads((HERE / "model.json").read_text())
    try:
        with llm.client().beta.messages.stream(
            model=llm.MODEL,
            max_tokens=16000,
            betas=[llm.FALLBACK_BETA],
            fallbacks="default",
            system=llm.system_blocks(),
            thinking={"type": "adaptive"},
            output_config={"effort": "medium"},
            messages=[{"role": "user", "content": INSTRUCTIONS + question}],
        ) as stream:
            for delta in stream.text_stream:
                yield {"type": "text", "text": delta}
            msg = stream.get_final_message()
    except Exception as exc:  # API errors reach the page as a visible failure
        yield {"type": "error", "message": f"{type(exc).__name__}: {exc}"}
        return

    if msg.stop_reason == "refusal":
        yield {"type": "error", "message": f"the model refused to answer ({msg.stop_details})"}
        return
    text = "".join(b.text for b in msg.content if b.type == "text")
    done = {
        "type": "done",
        "citations": citations(text, model),
        "usage": {k: v for k, v in msg.usage.to_dict().items() if isinstance(v, int)},
        "model": msg.model,
        "stop_reason": msg.stop_reason,
    }
    yield done
