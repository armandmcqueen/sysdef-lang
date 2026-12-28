"""Shared LLM plumbing for derive.py (precompute) and ask.py (live Q&A).

One rule runs through both: the model is given the sysdef and nothing else,
and everything it claims must point back into it.
"""

import json
import re
from pathlib import Path

import anthropic

HERE = Path(__file__).resolve().parent
SYSDEF = HERE.parent
MODEL = "claude-opus-5-5"
FALLBACK_BETA = "server-side-fallback-2026-07-01"

GROUNDING = """You are reading a "sysdef": a description of a software system written as a tree of YAML units in two layers. `hl/` holds the human's high-level intent; `fsl/` holds detailed implementation decisions. Every unit, requirement, data entry, behavior and config entry has a fully qualified name (FQN) such as `Codex.Core.Turn.turn-loop`. Text in square brackets like [Codex.Core.Turn] is a reference to another entity.

The complete sysdef follows. It is your ONLY source. Do not use anything you know about this system from elsewhere. If the sysdef does not say something, it is unknown.

Citation rules, which are machine-checked:
- Cite an entity by its exact FQN as it appears in the sysdef.
- A "quote" must be copied verbatim from the text of the entity you cite it from (the unit's own description/connections, or that exact requirement/data/behavior/config entry). Do not paraphrase inside a quote. Keep quotes short: one clause or sentence. You may elide the middle with "..." but each remaining piece must be verbatim.
- A "step" is the step number as written in that behavior ("3", or "4b" for a lettered sub-step).
- Any citation whose FQN does not exist, or whose quote is not in that entity's text, is deleted, and claims left without a citation are deleted too."""


def tree_context() -> str:
    """Every YAML file verbatim, each under a header naming its path."""
    parts = []
    for layer in ("hl", "fsl"):
        for p in sorted((SYSDEF / layer).rglob("*.yaml")):
            parts.append(f"=== {p.relative_to(SYSDEF).as_posix()} ===\n{p.read_text()}")
    return "\n\n".join(parts)


def system_blocks() -> list[dict]:
    """Stable system prompt: rules + the whole tree, cached so repeated calls are cheap."""
    return [
        {"type": "text", "text": GROUNDING},
        {"type": "text", "text": tree_context(), "cache_control": {"type": "ephemeral", "ttl": "1h"}},
    ]


def client() -> anthropic.Anthropic:
    return anthropic.Anthropic(max_retries=4)


def norm(s: str) -> str:
    """Normalize for quote matching: case, whitespace, brackets, backticks, curly quotes."""
    s = s.replace("“", '"').replace("”", '"').replace("‘", "'").replace("’", "'")
    s = re.sub(r"[\[\]`*]", "", s)
    return re.sub(r"\s+", " ", s).strip().lower()


def entity_text(model: dict, fqn: str) -> str:
    e = model["entities"].get(fqn)
    return "" if not e else norm("\n".join(rec.get("text", "") for rec in e["layers"].values()))


def step_text(model: dict, fqn: str, step: str) -> str | None:
    """Text of one step ("3" = the step with its sub-steps, "4b" = that sub-step), or None."""
    e = model["entities"].get(fqn)
    for rec in (e["layers"].values() if e else []):
        for s in rec.get("steps", []):
            if s["n"] == str(step):
                return norm(" ".join([s["text"]] + [x["text"] for x in s["sub"]]))
            for x in s["sub"]:
                if s["n"] + x["n"] == str(step):
                    return norm(x["text"])
    return None


def quote_ok(model: dict, fqn: str, quote: str, step: str | None = None) -> bool:
    """True if every "..."-separated piece of the quote appears, in order, in the entity's
    text. When a step is cited, the quote must sit inside that step, not just the behavior."""
    hay = entity_text(model, fqn)
    if step not in (None, ""):
        st = step_text(model, fqn, str(step))
        if st is None:
            return False
        hay = st
    pos = 0
    pieces = [norm(p) for p in re.split(r"\.\.\.|\u2026", quote)]
    pieces = [p.strip(" .,;:") for p in pieces if p.strip(" .,;:")]
    if not pieces or sum(len(p) for p in pieces) < 8:
        return False
    for p in pieces:
        i = hay.find(p, pos)
        if i < 0:
            return False
        pos = i + len(p)
    return True


def step_ok(model: dict, fqn: str, step: str) -> bool:
    e = model["entities"].get(fqn)
    if not e:
        return False
    for rec in e["layers"].values():
        for s in rec.get("steps", []):
            if s["n"] == str(step) or any(s["n"] + x["n"] == str(step) for x in s["sub"]):
                return True
    return False


def parse_json(text: str):
    """Parse a JSON reply, tolerating a ```json fence around it."""
    t = text.strip()
    m = re.match(r"^```(?:json)?\s*(.*?)\s*```$", t, re.S)
    return json.loads(m.group(1) if m else t)
