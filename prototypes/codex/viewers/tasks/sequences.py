"""P4 / P17: read each behavior's numbered steps as a sequence of messages between parties.

Second version. The first flattened "A or B" into a sequence, lost nesting (a condition
inside a loop), sometimes cited the wrong step, and mapped parties to entities with no
quote behind the mapping. This one asks for nested frames with explicit branches, flags
ends of a message that the prose does not state, and a quoted basis for each party.
"""

PROMPT = """Task: turn behaviors into sequence diagrams.

For each behavior FQN listed below, read its numbered steps in the FSL and extract who sends what to whom, in order.

Parties ("participants"):
- The things that act or are acted on in the steps: units, actors, external systems. The behavior's owning unit is ALWAYS a participant (it is the default actor of its own steps).
- "entity": the most specific FQN of a UNIT or ACTOR in the sysdef that the text supports. If the prose names a party that has no entity in the sysdef, set "entity" to null. Never invent an FQN and never force a party into a unit the text does not support.
- "words": the words the behavior's own text uses for this party, copied verbatim from the behavior (e.g. "the model", "the tool router"). For the owning unit when the steps never name it, use "".
- "basis": where the sysdef shows that these words mean this entity: {"fqn": "<an entity whose text shows it>", "quote": "<verbatim from that entity>"}. Often this is a reference in the step itself (quote the phrase containing it), or a sentence in the owning unit's description or connections. Omit "basis" when entity is null or when it is the owning unit.

Messages:
- One interaction a step describes: from one participant to another, or to itself for an internal action that matters to the flow. "label": a short plain phrase (max ~8 words).
- Every message MUST carry "fqn" (the behavior), the "step" it comes from ("3", or "4b" for a lettered sub-step) and a verbatim "quote" FROM THAT STEP that shows the interaction. Quote a whole clause (roughly 6 to 30 words), not a fragment.
- If the step's text does not say who sends or who receives (passive voice, e.g. "the result goes back as the tool output"), still give your best reading but set "from_stated": false and/or "to_stated": false. Default is true.
- Only extract what the steps state. Skip steps that describe no interaction. Do not add messages to make the flow look complete.

Control flow ("frames"):
- When a message happens only under a condition, repeatedly, or as one of several alternatives, give "frames": the list of enclosing frames, OUTERMOST FIRST. Each frame: {"id": "<short id unique within this behavior>", "type": "loop" | "opt" | "alt", "label": "<the condition or repetition in the prose's words>", "branch": "<for alt only: the name of this alternative in the prose's words>"}.
- "opt" = happens only if the condition holds. "loop" = repeats. "alt" = mutually exclusive alternatives ("A or B", "otherwise", "else"): the messages of each alternative share the frame "id" and differ in "branch".
- Messages inside the same frame use the same "id". A condition inside a loop is a frame nested in the loop frame: list both, loop first. Lettered sub-steps under a step that says "Loop:" are inside that loop.
- Omit "frames" for unconditional messages.

If a behavior's steps involve fewer than two distinct parties, return it with an empty "messages" list.

JSON shape:
{"items": [
  {"behavior": "<behavior FQN>",
   "summary": "<one plain sentence: what this behavior accomplishes>",
   "participants": [{"id": "a", "label": "<short display name>", "entity": "<FQN or null>", "words": "...", "basis": {"fqn": "...", "quote": "..."}}],
   "messages": [{"from": "a", "to": "b", "label": "...", "fqn": "<the behavior FQN again>", "step": "3", "quote": "...", "to_stated": true, "frames": [{"id": "f1", "type": "loop", "label": "..."}, {"id": "f2", "type": "alt", "label": "...", "branch": "..."}]}]
  }
]}"""

BATCH = 8


def batches(model):
    fqns = [f for f, e in model["entities"].items() if e["layers"].get("fsl", {}).get("kind") == "behavior" and e["layers"]["fsl"].get("steps")]
    return ["Behaviors to process in this call:\n" + "\n".join(fqns[i:i + BATCH]) for i in range(0, len(fqns), BATCH)]


def post(data, model):
    import llm
    ents = model["entities"]
    out = []
    stats = {"messages": 0, "end_not_stated": 0, "party_words_not_in_text": 0, "parties_with_basis": 0, "parties_resolved": 0}
    for it in data["items"]:
        b = it.get("behavior")
        if b not in ents:
            continue
        btext = llm.entity_text(model, b)
        for p in it.get("participants", []):
            ent = p.get("entity")
            if ent and (ent not in ents or ents[ent]["kind"] not in ("unit", "actor")):
                p["entity"] = None  # an invented or non-party name: fall back to the prose's words
            # "words" must be the behavior's own words; if not, say so instead of showing them as a quote
            w = llm.norm(p.get("words") or "")
            p["words_in_text"] = bool(w) and w in btext
            if p.get("words") and not p["words_in_text"]:
                stats["party_words_not_in_text"] += 1
            if p.get("entity"):
                stats["parties_resolved"] += 1
                if isinstance(p.get("basis"), dict) and p["basis"].get("quote"):
                    stats["parties_with_basis"] += 1
                else:
                    p.pop("basis", None)  # failed the grounding check or absent: mapping is unquoted
        ids = {p["id"] for p in it.get("participants", [])}
        msgs = []
        for m in it.get("messages", []):
            if not (m.get("from") in ids and m.get("to") in ids and m.get("fqn") == b and m.get("quote") and m.get("step")):
                continue
            frames = [f for f in (m.get("frames") or []) if isinstance(f, dict) and f.get("id") and f.get("type") in ("loop", "opt", "alt")]
            m["frames"] = frames
            # Kept for pages written against the first version: the innermost frame as {type, label}.
            if frames:
                m["when"] = {"type": frames[-1]["type"], "label": frames[-1].get("label", "")}
            else:
                m.pop("when", None)
            m["from_stated"] = m.get("from_stated", True) is not False
            m["to_stated"] = m.get("to_stated", True) is not False
            stats["messages"] += 1
            stats["end_not_stated"] += (not m["from_stated"]) or (not m["to_stated"])
            msgs.append(m)
        it["messages"] = msgs
        used = {m["from"] for m in msgs} | {m["to"] for m in msgs}
        it["participants"] = [p for p in it["participants"] if p["id"] in used]
        owner = ents[b]["owner"]
        it["owner_is_party"] = any(p.get("entity") == owner for p in it["participants"])
        out.append(it)
    data["items"] = out
    data["with_diagram"] = sum(1 for it in out if len(it["participants"]) >= 2)
    data["stats"] = stats
    return data
