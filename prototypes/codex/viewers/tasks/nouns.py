"""P8: for each data entry, who touches it and how its states change. The YAML references
only ~45 of 190 data entries; usage mostly has to be read out of behavior prose."""
import sys
from pathlib import Path
sys.path.insert(0, str(Path(__file__).parent))
from _common import names, subsystems

PROMPT = """Task: for each data entry listed below, find where the sysdef shows it being used.

For each data entry return:
- "usage": behavior steps, requirements or units (anywhere in the sysdef, not only the owning unit) whose text shows this data being created, read, updated, persisted or deleted. Each is a citation with a verbatim quote from the cited entity (and "step" for a behavior step). "op" is one of "create", "read", "update", "persist", "delete", or null when the text shows involvement but not which. Up to 6, most informative first. Do not cite the data entry itself.
- "transitions": ONLY if the data has named states AND the sysdef says what moves it from one state to another. Each: {"from": "<state>", "to": "<state>", "trigger": "<short plain phrase>", "fqn": "<entity whose text says so>", "quote": "<verbatim>"}. Use state names exactly as the sysdef writes them. If the text lists states but not how they change, return [].
- "plain": one plain sentence saying what this thing is, for a glossary. Use only what the sysdef says.
If nothing in the sysdef shows the data being used, return empty lists.

JSON shape:
{"items": [{"data": "<data FQN>", "plain": "...", "usage": [{"fqn": "...", "step": "2", "quote": "...", "op": "read"}], "transitions": [{"from": "...", "to": "...", "trigger": "...", "fqn": "...", "quote": "..."}]}]}"""


def batches(model):
    out = []
    root = next(f for f, e in model["entities"].items() if not e["owner"])
    for sub in [root] + subsystems(model):
        d = [f for layer in ("hl", "fsl") for f in names(model, sub, {"data"}, layer) if not (sub == root and f.count(".") != 1)]
        d = list(dict.fromkeys(d))
        for i in range(0, len(d), 20):
            out.append("Data entries to process in this call:\n" + "\n".join(d[i:i + 20]))
    return out


def post(data, model):
    ents = model["entities"]
    seen, out = set(), []
    for it in data["items"]:
        d = it.get("data")
        if d not in ents or d in seen:
            continue
        seen.add(d)
        it["usage"] = [c for c in it.get("usage", []) if c.get("quote") and c["fqn"] != d]
        it["transitions"] = [t for t in it.get("transitions", []) if t.get("quote") and t.get("from") and t.get("to")]
        out.append(it)
    data["items"] = out
    return data
