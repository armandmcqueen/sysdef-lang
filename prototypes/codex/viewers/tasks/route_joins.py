"""P3: a targeted second read for route stages that no earlier stage links into.

`continuations` was batched by subsystem and can simply have missed a link. This asks,
for each still-unjoined stage of its route, which EARLIER stage's step hands work to it.
"none" is a correct answer: the model must not force a link."""
import json
from collections import defaultdict
from pathlib import Path

HERE = Path(__file__).resolve().parent.parent

PROMPT = """Task: a route of behaviors (the main path of one user request) has stages that no earlier stage is known to hand work to. For each such stage, decide whether the sysdef's text shows a step of an EARLIER stage handing work to it.

A step of behavior A hands work to behavior B when the step says (by reference, by naming B's unit, or by clearly describing B's job) that the work described there is carried out by B.

Rules:
- "from" must be one of the listed earlier stages, with the handing-off step number and a verbatim quote from THAT step.
- "to" is the stage itself, with a verbatim quote from ITS text (intro or a step) showing it is the thing that does that work.
- "confidence": "stated" if the step references the stage or its unit by name; "inferred" if you matched on the description of the work.
- Do NOT force a link. If no step of any listed earlier stage hands work to the stage, answer {"to_stage": "<stage FQN>", "none": true, "why": "..."}. "none" is a correct and expected answer. A link that merely shares a topic, or that runs the other way (the stage calling the earlier one), is "none".
- Exactly one item per stage. If several earlier stages hand work to it, report the latest one in the list.
- "why": one short plain sentence.

JSON shape:
{"items": [{"to_stage": "<stage FQN>", "from": {"fqn": "<earlier stage>", "step": "3", "quote": "..."}, "to": {"fqn": "<stage FQN>", "quote": "..."}, "confidence": "stated", "why": "..."}, {"to_stage": "<stage FQN>", "none": true, "why": "..."}]}"""


def unjoined(model):
    """Route stages with no caller among earlier stages: no direct link (source or
    continuations) and no bridge of at most 2 intermediate behaviors. Mirrors p03-follow.html."""
    ents = model["entities"]
    is_b = lambda f: ents.get(f, {}).get("kind") == "behavior"
    cont = json.loads((HERE / "derived" / "continuations.json").read_text())
    adj = defaultdict(set)
    for r in model["refs"]:
        if r["via"] == "prose" and is_b(r["src"]) and is_b(r["target"]) and r["src"] != r["target"]:
            adj[r["src"]].add(r["target"])
    for it in cont["items"]:
        if is_b(it["from"]["fqn"]) and is_b(it["to"]["fqn"]):
            adj[it["from"]["fqn"]].add(it["to"]["fqn"])

    def dist(a, b):
        seen, frontier, d = {a}, [a], 0
        while frontier and d < 3:
            d += 1
            nxt = []
            for x in frontier:
                for y in adj[x]:
                    if y == b:
                        return d
                    if y not in seen:
                        seen.add(y); nxt.append(y)
            frontier = nxt
        return None

    route = [r["fqn"] for r in cont["route"] if is_b(r["fqn"])]
    return route, [i for i in range(1, len(route)) if not any(dist(route[j], route[i]) for j in range(i))]


def batches(model):
    route, idx = unjoined(model)
    parts = []
    for i in idx:
        parts.append(f"Stage: {route[i]}\nEarlier stages, in route order:\n" + "\n".join(f"  {f}" for f in route[:i]))
    return ["Decide these stages:\n\n" + "\n\n".join(parts)]


def post(data, model):
    route, idx = unjoined(model)
    want = {route[i]: set(route[:i]) for i in idx}
    out = []
    for it in data["items"]:
        st = it.get("to_stage")
        if st not in want:
            continue
        if it.get("none"):
            out.append({"to_stage": st, "none": True, "why": it.get("why", "")})
            continue
        f, t = it.get("from"), it.get("to")
        # Both ends must have survived the grounding check, and be the stage and an earlier stage.
        ok = (isinstance(f, dict) and isinstance(t, dict) and f.get("quote") and t.get("quote") and f.get("step")
              and t.get("fqn") == st and f.get("fqn") in want[st])
        if ok:
            out.append(it)
        else:
            out.append({"to_stage": st, "none": True, "dropped": True,
                        "why": "The model proposed a link, but one end failed the quote check, so it was dropped."})
    data["items"] = out
    return data
