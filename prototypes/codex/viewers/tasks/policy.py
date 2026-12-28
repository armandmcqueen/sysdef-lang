"""P9: read the four Safety.Approvals behaviors as an executable decision table.

The page runs the table; it never decides anything itself. So every rule must
carry the step that says so, and post() below drops any rule whose citation
does not hold up (the generic grounding check validates FQN/quote/step; post()
adds: the quote must sit inside the cited step, and the rule must be
well-formed against the declared inputs)."""
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent.parent))
import llm  # noqa: E402

BEHAVIORS = [
    "Codex.Safety.Approvals.requirement-mapping",
    "Codex.Safety.Approvals.route-request",
    "Codex.Safety.Approvals.attempt-with-escalation",
    "Codex.Safety.Approvals.escalate-on-denial",
]

PROMPT = """Task: read four behaviors as a decision table that a program can execute.

The behaviors (all in fsl/Codex/Safety/Approvals.yaml) describe, in numbered prose, how one sandboxable tool call is approved, sandboxed and retried:
- Codex.Safety.Approvals.requirement-mapping
- Codex.Safety.Approvals.route-request
- Codex.Safety.Approvals.attempt-with-escalation
- Codex.Safety.Approvals.escalate-on-denial
Read them together with everything else in that file: the config entries (approval-policy, approvals-reviewer), the data entries (approval-requirement, approval-action, review-decision, session-approval-cache) and the human-checkpoint behavior. Those entries state facts the four behaviors rely on (for example what a human checkpoint may be answered with, what a human checkpoint does with the session cache, when `bypass_sandbox` can be set) and a rule or constraint may cite them. Use ONLY what the texts in that file say. Other behaviors they reference (Guardian review, hooks, sandbox selection, the network proxy) are outside the table: where the four behaviors branch on what one of those returned, make that return value an input.

Produce:

1. "inputs": every independent fact the four behaviors branch on. Each is one dimension with a closed list of values, in the sysdef's own words/code names. Include at least: the approval policy; the approvals reviewer; the granular switches the steps name (each its own on/off input); the execpolicy decision; whatever the steps distinguish about a prompt (e.g. rule-driven vs heuristic dangerous-command); whether the tool has its own evaluation; hook outcome; what Guardian and the person answer; whether automatic review is forced; strict auto-review; escalation requests; deny-read entries; how the first attempt ends; what caused a sandbox denial; whether the tool escalates; and anything else a step branches on. Do not include a dimension no step branches on. For each input give "default" only if the sysdef states a default for it (otherwise null), and "about": one citation showing where the sysdef names this dimension or its values.

2. "derived": intermediate results that rules compute and later rules read (for example the approval requirement, who approved the call, how the first attempt runs). Each has a closed list of values. A derived variable has the value "unset" until a rule sets it; you may use "unset" in conditions.

3. "stages": the decision points, in the order a call meets them. A stage belongs to exactly one of the four behaviors ("behavior") and usually corresponds to one numbered step, or a few steps that are decided together. Give each a short "title" in the prose's words. "start" names the first stage.

4. "items": the rules. Each rule belongs to one stage and says: when these conditions hold, this is what the cited step says happens, and where the call goes next.
   - "when": an object mapping an input or derived id to a list of values; the condition holds if the variable's current value is in the list. All listed variables must hold (AND). For OR across different variables write separate rules. An empty object means "always".
   - Within a stage, rules are tried in "order" (ascending) and the first whose "when" holds fires. BUT write every rule so its "when" is correct on its own, without relying on earlier rules having been tried: spell out the full condition (including the exclusions) each time. A rule that loses its citation is deleted, and the remaining rules must still be right.
   - "outcome": one short plain sentence saying what happens, staying close to the step's wording.
   - "set": derived variables this rule assigns (object id -> value), or {}.
   - "next": the id of the stage the call goes to, or null if the call's handling ends here. When it ends, "result" is a short phrase for the final result in the prose's words (e.g. what is returned to the model); otherwise "result" is null.
   - "basis": "stated" if the cited text says this outcome for this case in so many words; "by exclusion" if the cited text only lists the OTHER cases (or the exceptions) and this rule is what remains, or if it is otherwise your inference from what the text leaves out. Be strict: when in doubt, "by exclusion".
   - "cites": one or more citations. At least one must be {"fqn": the stage's own behavior, "step": the step number, "quote": verbatim words FROM THAT STEP that state this rule}. Further citations may point at any entry of Codex.Safety.Approvals: another of its behaviors (with "step"), or a data/config entry ({"fqn", "quote"}, no "step") when that entry is what settles the case. Example: whether a human checkpoint consults the session cache is settled by the session-approval-cache data entry, so the rules for asking the person about a human checkpoint must not depend on the cache and must cite that entry. A quote with a step must be inside that step's text. The unnumbered sentences at the end of requirement-mapping ("Tools without their own evaluation use a default: ...") count as part of step 4. A rule with no valid citation is deleted, so never write a rule the steps do not state. If a rule follows only from combining two steps, cite both.
   - Do not create loops between stages. Where the prose asks a question a second time (the retry question in escalate-on-denial), model the second answer with its own input(s) and its own stage(s), citing the steps that govern it.
   - Do not fill gaps. If, for some combination of values, the steps do not say what happens, write NO rule for it: the program will report "the sysdef does not decide this combination". A stage with no matching rule is the honest result. In particular do not add catch-all "otherwise continue" rules unless a step actually says "otherwise".

5. "constraints": the inputs are not all independent. Wherever a text in the file says a value can only occur in certain circumstances, emit a constraint: {"input": input id, "values": [the restricted value(s)], "only_when": a condition in the same shape as a rule's "when" (over inputs and/or derived variables) under which those values are possible, "what": one short plain sentence, "cites": [citations with verbatim quotes; data/config entries and the human-checkpoint behavior are allowed]}. Examples of the kind to look for: an execpolicy `bypass_sandbox` exists only with an allow decision; what a human checkpoint can be answered with; decisions only automatic review produces. A citation of a behavior (including human-checkpoint) MUST carry the "step" the quote is in; a citation of a data/config entry has no step. Be sure to cover what a human checkpoint can be answered with (human-checkpoint step 1: for the person's answer AND for the retry answer). Only constraints a text states; a constraint without a valid citation is deleted. In "only_when", a derived variable that is still "unset" is treated by the program as satisfying the condition, so you need not list "unset".

6. "undecided": an explicit list of the input combinations the prose does not decide, or decides ambiguously. Each: "when" (same shape as a rule's "when"; it is evaluated when the call ARRIVES at "stage", so it may use inputs and any derived variable set by then), "stage" (the stage id where the path gets stuck or is ambiguous; required), "blocks" (true if the texts give no answer at all for this case, so the program must stop there and say so; false if you did write rules for the case but the wording is ambiguous or a detail is left open, in which case the note is shown on that step), "what" (one plain sentence: what the prose leaves open), and "near": citations of the step(s) closest to the gap. A "blocks": true entry takes precedence over rules at its stage, so use it for states the prose never contemplates: in particular, check whether the prose says a first attempt that ran UNSANDBOXED can end in a sandbox denial; if it does not, that state is undecided and must block where the attempt's result is read, with "when" written on the derived variable that records how the first attempt ran. Be thorough: check each stage for value combinations no rule covers, and for steps whose wording could be read two ways.

7. "examples": ready-made input assignments for the page's example buttons. For each scenario name below, give {"name": the name exactly as written, "values": {every input id: one of its values}}. Choose the values the name states; for everything the name does not state use this baseline: policy on-request, reviewer user, granular switches on, the tool has its own evaluation, a rule-driven `prompt` decision, no bypass, restricted filesystem profile, strict auto-review off, automatic review not forced, no hook decision, Guardian approves when offered, a capable client connected, no session-cache hit, the person approves (plain approval), call not cancelled, no escalation request, no deny-read entries, the first attempt ends in a sandbox denial, the denial is NOT caused by the network, the tool escalates, the retry question is approved (plain approval).
Scenario names:
- "on-request + sandbox denial, not the network"
- "policy never + a prompt verdict"
- "on-request + network proxy blocks a host"
- "granular + sandbox_approval off + rule-driven prompt"
- "untrusted + allow verdict"
- "prompt-user verdict + reviewer auto_review"
- "hook deny"
- "granular + auto_review + Guardian declines to decide"
- "deny-read entries + network denial + on-request"

JSON shape:
{"inputs": [{"id": "approval_policy", "label": "Approval policy", "values": ["untrusted", "on-request", "granular", "never"], "default": "on-request", "about": {"fqn": "...", "quote": "..."}}],
 "derived": [{"id": "requirement", "label": "...", "values": ["..."]}],
 "stages": [{"id": "s1", "behavior": "<one of the four FQNs>", "title": "..."}],
 "start": "s1",
 "items": [{"id": "r1", "stage": "s1", "order": 1, "when": {"approval_policy": ["never"]}, "outcome": "...", "set": {"requirement": "forbidden"}, "next": "s2", "result": null, "basis": "stated", "cites": [{"fqn": "...", "step": "3", "quote": "..."}]}],
 "constraints": [{"input": "...", "values": ["..."], "only_when": {"...": ["..."]}, "what": "...", "cites": [{"fqn": "...", "quote": "..."}]}],
 "undecided": [{"when": {"...": ["..."]}, "stage": "s3", "blocks": true, "what": "...", "near": [{"fqn": "...", "step": "1", "quote": "..."}]}]}

Ids are short snake_case. Values are strings."""


def _step_text(model, fqn, step):
    for rec in model["entities"][fqn]["layers"].values():
        for s in rec.get("steps", []):
            if s["n"] == str(step):
                return s["text"] + " " + " ".join(x["text"] for x in s["sub"])
            for x in s["sub"]:
                if s["n"] + x["n"] == str(step):
                    return x["text"]
    return ""


def _quote_in(text, quote):
    """Same matching as the grounding check, but against one step's text."""
    import re
    hay, pos = llm.norm(text), 0
    pieces = [llm.norm(p).strip(" .,;:") for p in re.split(r"\.\.\.|…", quote)]
    for p in [p for p in pieces if p]:
        i = hay.find(p, pos)
        if i < 0:
            return False
        pos = i + len(p)
    return True


UNIT = "Codex.Safety.Approvals"


def _cite_ok(model, c):
    """A citation must stay inside the Approvals unit. Behavior steps need a step and the
    quote inside it; data/config entries need a quote (the generic check validated it)."""
    e = model["entities"].get(c.get("fqn"))
    if not e or e.get("owner") != UNIT or not c.get("quote"):
        return False
    kinds = {rec["kind"] for rec in e["layers"].values()}  # the entity-level kind can differ per layer
    if "behavior" in kinds:
        return bool(c.get("step")) and _quote_in(_step_text(model, c["fqn"], c["step"]), c["quote"])
    return bool(kinds & {"data", "config"})


def post(data, model):
    rejected = []  # rules removed here, with the reason, shown on the page
    inputs = {i["id"]: i for i in data.get("inputs", []) if i.get("id") and i.get("values")}
    derived = {d["id"]: d for d in data.get("derived", []) if d.get("id") and d.get("values")}
    for d in derived.values():
        if "unset" not in d["values"]:
            d["values"] = ["unset"] + d["values"]
    data["stages"] = [s for s in data.get("stages", []) if s.get("behavior") in BEHAVIORS]
    stages = {s["id"] for s in data["stages"]}
    allowed = {k: set(v["values"]) for k, v in {**inputs, **derived}.items()}

    def when_ok(when):
        return isinstance(when, dict) and all(k in allowed and isinstance(v, list) and v and set(v) <= allowed[k] for k, v in when.items())

    stage_beh = {s["id"]: s["behavior"] for s in data["stages"]}
    out = []
    for r in data["items"]:
        r["cites"] = [c for c in r.get("cites", []) if _cite_ok(model, c)]
        why = None
        if not r["cites"]:
            why = "no citation whose quote is inside the cited step"
        elif r.get("stage") not in stages:
            why = "unknown stage"
        elif not any(c["fqn"] == stage_beh[r["stage"]] and c.get("step") for c in r["cites"]):
            why = "no citation from the stage's own behavior"
        elif not when_ok(r.get("when", {})):
            why = "condition uses an undeclared variable or value"
        elif r.get("next") is not None and r["next"] not in stages:
            why = "next stage does not exist"
        elif any(k not in derived or v not in allowed[k] for k, v in (r.get("set") or {}).items()):
            why = "sets an undeclared variable or value"
        if why:
            rejected.append({"id": r.get("id"), "stage": r.get("stage"), "why": why, "outcome": r.get("outcome")})
        else:
            r["set"] = r.get("set") or {}
            r["when"] = r.get("when") or {}
            r["basis"] = "stated" if r.get("basis") == "stated" else "by exclusion"
            out.append(r)
    data["items"] = sorted(out, key=lambda r: (r["stage"], r.get("order", 0)))
    data["inputs"], data["derived"] = list(inputs.values()), list(derived.values())
    data["undecided"] = [u for u in data.get("undecided", []) if u.get("what") and u.get("stage") in stages and when_ok(u.get("when", {}))]
    cons = []
    for c in data.get("constraints", []):
        raw_cites = list(c.get("cites", []))
        c["cites"] = [x for x in raw_cites if _cite_ok(model, x)]
        if (c["cites"] and c.get("input") in inputs and c.get("values") and set(c["values"]) <= allowed[c["input"]]
                and c.get("only_when") and when_ok(c["only_when"])):
            cons.append(c)
        else:
            rejected.append({"id": "constraint on " + str(c.get("input")), "stage": None, "why": "constraint without a valid citation or malformed", "outcome": c.get("what"), "raw": {**c, "cites_given": raw_cites}})
    data["constraints"] = cons
    data["examples"] = [e for e in data.get("examples", []) if e.get("name") and isinstance(e.get("values"), dict)
                        and all(k in inputs and v in allowed[k] for k, v in e["values"].items())]
    data["rejected_rules"] = rejected
    return data
