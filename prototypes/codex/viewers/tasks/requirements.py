"""P7 / P13: how each requirement is met, and which FSL requirements refine an HL promise.
Only ~38 of the FSL's requirements are cited by reference in the YAML; this reads the rest."""
import sys
from pathlib import Path
sys.path.insert(0, str(Path(__file__).parent))
from _common import names, subsystems

PROMPT = """Task: for each requirement listed below, find what in the sysdef keeps that promise.

A requirement (a `must` or `must_not` entry) often makes several distinct claims in one sentence. Treat each claim ("clause") separately.

For each requirement return:
- "met_by": the behavior steps, data entries, config entries or units whose text shows HOW the requirement is kept. Up to 6. Do not cite the requirement itself. Each is a citation with:
    - "fqn", and "step" when it is a behavior step;
    - "quote": verbatim from the cited entity. Quote a whole clause or sentence that makes sense on its own (roughly 8 to 40 words), not a fragment;
    - "covers": the clause of the REQUIREMENT that this passage addresses, copied verbatim from the requirement's own text;
    - "role": "mechanism" if the passage shows how that clause is enforced or carried out; "case" if it shows one instance of it; "precondition" if it only sets up the situation; "definition" if it only defines a term involved.
  Prefer "mechanism" passages. Do not include a passage that is merely on the same topic.
- "uncovered": the clauses of the requirement (verbatim from the requirement's text) for which you found NO passage showing how they are kept. Empty list if every clause has one.
- "coverage": "full" if every clause has a mechanism passage; "partial" if some do; "none" if none do.
- "refined_by": ONLY for requirements that live in the HL: FSL requirements (must/must_not entries in fsl/, possibly under a different name) that state the same promise more precisely. Each is a citation with a verbatim "quote" from that FSL requirement and "covers": the clause of the HL requirement it restates (verbatim). Up to 4. Do not list a requirement that is merely related.
- "note": one short plain sentence on how the promise is kept, or "" if you found nothing.
If the sysdef does not show how a requirement is kept, return empty lists and coverage "none". Do not stretch.

JSON shape:
{"items": [{"req": "<requirement FQN>", "coverage": "partial", "met_by": [{"fqn": "...", "step": "2", "quote": "...", "covers": "...", "role": "mechanism"}], "uncovered": ["..."], "refined_by": [{"fqn": "...", "quote": "...", "covers": "..."}], "note": "..."}]}"""


def batches(model):
    out = []
    root = next(f for f, e in model["entities"].items() if not e["owner"])
    for sub in [root] + subsystems(model):
        reqs = []
        for layer in ("hl", "fsl"):
            for f in names(model, sub, {"must", "must_not"}, layer):
                if sub == root and f.count(".") != 1:
                    continue  # the root batch takes only system-level requirements
                if f not in reqs:
                    reqs.append(f)
        for i in range(0, len(reqs), 25):
            out.append("Requirements to process in this call:\n" + "\n".join(reqs[i:i + 25]))
    return out


def post(data, model):
    import llm
    ents = model["entities"]
    seen, out = set(), []
    for it in data["items"]:
        r = it.get("req")
        if r not in ents or r in seen:
            continue
        seen.add(r)

        def clause_ok(c):  # a "covers"/"uncovered" clause must be verbatim in the requirement itself
            return bool(c) and llm.quote_ok(model, r, c)

        met, keys = [], set()
        for c in it.get("met_by", []):
            k = (c["fqn"], str(c.get("step")))
            if not c.get("quote") or c["fqn"] == r or k in keys:
                continue
            keys.add(k)
            if not clause_ok(c.get("covers")):
                c["covers"] = None  # the passage stays; the unverifiable clause label goes
            if c.get("role") not in ("mechanism", "case", "precondition", "definition"):
                c["role"] = None
            met.append(c)
        it["met_by"] = met
        ref, keys = [], set()
        for c in it.get("refined_by", []):
            if (not c.get("quote") or c["fqn"] == r or c["fqn"] in keys
                    or ents[c["fqn"]]["layers"].get("fsl", {}).get("kind") not in ("must", "must_not")):
                continue
            keys.add(c["fqn"])
            if not clause_ok(c.get("covers")):
                c["covers"] = None
            ref.append(c)
        it["refined_by"] = ref
        it["uncovered"] = [c for c in it.get("uncovered", []) if clause_ok(c)]
        # Coverage is recomputed from what survived, not taken on the model's word.
        mech = [c for c in met if c.get("role") == "mechanism"]
        it["coverage"] = "none" if not met else ("full" if mech and not it["uncovered"] and it.get("coverage") == "full" else "partial")
        out.append(it)
    data["items"] = out
    return data
