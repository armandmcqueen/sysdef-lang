"""P16: requirements and behavior steps that concern an actor without naming it.

The page finds entries that NAME a role by word matching. This reads for the rest:
entries about what a role does, decides, sees, is promised or is protected from,
where the role's name does not appear. One call per actor declared on the root unit.
"""

PROMPT = """Task: find what concerns one role (an actor) without naming it.

The root unit declares actors. For the actor named below, find requirements (`must` / `must_not` entries, in hl/ or fsl/) and numbered behavior steps (fsl/ or hl/) that concern that role WITHOUT naming it.

"Concerns the role" means the entry's own text states something this role does, decides, configures, sees, is asked, is promised, or is protected from, judged against the actor's own description and connections in the sysdef. "Without naming it" means the cited requirement or step does not contain the role's name in any spelling (for example "the User", "the user", "users", "an Administrator", "admin", "an integrator"). If the entry names the role, skip it: a word search already finds those.

Rules:
- Each item cites exactly one requirement, or exactly one behavior step. "fqn" is the requirement's or behavior's FQN. For a behavior step give "step" as written ("3", or "4b"); for a requirement omit "step".
- "quote" is copied verbatim from that requirement, or from that step: the clause that shows the role is concerned.
- "why" is one short plain sentence saying how the quoted text concerns this role. Say only what the quote and the actor's definition support.
- Only clear cases. A different actor's concern is not this actor's. Text that concerns only the model, a server or internal machinery concerns no actor: leave it out.
- Give the strongest cases, at most 40. If there are few or none, return few or none. Do not stretch.

JSON shape:
{"items": [{"role": "<actor FQN>", "fqn": "<requirement or behavior FQN>", "step": "3", "quote": "...", "why": "..."}]}"""


def actors(model):
    root = next(f for f, e in model["entities"].items() if not e["owner"])
    return model["entities"][root]["layers"]["hl"]["actors"]


def batches(model):
    return [f"Actor to process in this call: {a}" for a in actors(model)]


def post(data, model):
    ents, roles = model["entities"], set(actors(model))
    seen, out = set(), []
    for it in data["items"]:
        # The item is itself the citation (it has "fqn"), so the grounding check has
        # already removed any whose FQN, quote or step is not in the sysdef.
        kinds = {r["kind"] for r in ents[it["fqn"]]["layers"].values()}
        if it.get("role") not in roles or not it.get("quote") or not it.get("why"):
            continue
        if not kinds & {"must", "must_not", "behavior"}:
            continue
        if "behavior" not in kinds:
            it.pop("step", None)
        key = (it["role"], it["fqn"], str(it.get("step", "")))
        if key in seen:
            continue
        seen.add(key)
        out.append(it)
    data["items"] = out
    return data
