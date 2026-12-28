"""P3: which behavior carries a step's work onward. The YAML links behaviors to each
other in only ~57 places; this reads the rest out of the prose, with both ends quoted."""
import sys
from pathlib import Path
sys.path.insert(0, str(Path(__file__).parent))
from _common import names, subsystems

PROMPT = """Task: find where one behavior hands work on to another behavior.

A step of behavior A "continues into" behavior B when the step says (by reference, by naming B's unit, or by clearly describing B's job) that the work described there is carried out by B. Example: a step saying "run the tool calls through [Codex.Tools.Router]" continues into the Router behavior that dispatches a call.

Rules:
- Both ends must be BEHAVIORS that exist in the FSL.
- "from": the handing-off step, with a verbatim quote from that step.
- "to": the receiving behavior, with a verbatim quote from ITS text (its intro or a step) showing it is the thing that does that work.
- "confidence": "stated" if the step references B or B's unit by name; "inferred" if you matched on the description of the work.
- Only report a link the text supports. If a step names a unit and you cannot tell which of its behaviors continues the work, do not guess: leave it out.
- "why": one short plain sentence.

JSON shape:
{"items": [{"from": {"fqn": "<behavior A>", "step": "3", "quote": "..."}, "to": {"fqn": "<behavior B>", "quote": "..."}, "confidence": "stated", "why": "..."}]}"""

ROUTE = """Different task for this call. Return {"items": [], "route": [...]}.

"route" is the main path of one user request through the system, as an ordered list of BEHAVIOR FQNs from the FSL: from a client submitting a turn, through the engine's turn loop and model sampling, tool dispatch, approval and sandboxed execution, back to the result being recorded and streamed. Start from what [Codex.request-to-result] in the HL describes and pick, for each stage, the FSL behavior that carries it. 10 to 18 behaviors. Each entry: {"fqn": "<behavior FQN>", "stage": "<3-6 word plain name for this stage>", "quote": "<verbatim quote from that behavior showing it does this stage>"}."""


def batches(model):
    out = []
    for sub in subsystems(model):
        b = names(model, sub, {"behavior"})
        if b:
            out.append(f"Report links whose FROM behavior is one of these ({sub}):\n" + "\n".join(b))
    return out + [ROUTE]


def post(data, model):
    ents = model["entities"]
    def is_b(c):
        return isinstance(c, dict) and ents.get(c.get("fqn"), {}).get("layers", {}).get("fsl", {}).get("kind") == "behavior"
    data["items"] = [it for it in data["items"] if is_b(it.get("from")) and is_b(it.get("to")) and it["from"].get("quote") and it["to"].get("quote") and it["from"]["fqn"] != it["to"]["fqn"]]
    data["route"] = [r for r in data.get("route", []) if is_b(r)]
    return data
