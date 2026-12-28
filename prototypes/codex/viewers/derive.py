#!/usr/bin/env -S uv run --script
# /// script
# requires-python = ">=3.11"
# dependencies = ["anthropic>=1.0", "pyyaml>=6"]
# ///
"""
Derive an LLM-read artifact from the sysdef, and refuse anything ungrounded.

A task lives in tasks/<name>.py and defines:
  PROMPT            what to produce, and the JSON shape: {"items": [...], ...}
  batches(model)    optional: a list of extra instructions, one LLM call each;
                    their "items" are concatenated (for outputs too large for one reply)
  post(data, model) optional: task-specific cleanup after the grounding check

The grounding check is generic. Anywhere in the output, an object with an "fqn"
key is a citation. It is deleted unless the FQN exists, its "quote" (if any) is
verbatim in that entity's text, and its "step" (if any) exists in that behavior.
An item whose "cites" list ends up empty is dropped. Counts go into meta and are
shown on the page, so a reader sees how much the check removed.

Usage:
  uv run derive.py <task> [--effort high] [--only N]   # --only: run just the first N batches
"""

import argparse
import importlib.util
import json
import sys
import time
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))
import llm  # noqa: E402


def call(cli, system, prompt: str, effort: str) -> tuple[dict, dict]:
    """One generation over the cached tree. Returns (parsed JSON, usage)."""
    for attempt in range(3):
        with cli.beta.messages.stream(
            model=llm.MODEL,
            max_tokens=64000,
            betas=[llm.FALLBACK_BETA],
            fallbacks="default",
            system=system,
            thinking={"type": "adaptive"},
            output_config={"effort": effort},
            messages=[{"role": "user", "content": prompt + "\n\nReply with a single JSON object and nothing else."}],
        ) as stream:
            msg = stream.get_final_message()
        if msg.stop_reason == "refusal":
            raise RuntimeError(f"model refused: {msg.stop_details}")
        text = "".join(b.text for b in msg.content if b.type == "text")
        usage = msg.usage.to_dict()
        try:
            if msg.stop_reason == "max_tokens":
                raise ValueError("reply hit max_tokens; split the task into more batches")
            return llm.parse_json(text), usage
        except (json.JSONDecodeError, ValueError) as exc:
            print(f"  attempt {attempt + 1}: unusable reply ({exc})")
    raise RuntimeError("no parseable reply after 3 attempts")


def ground(node, model: dict, dropped: list):
    """Recursively delete invalid citations. Returns the cleaned node, or None to delete it."""
    if isinstance(node, list):
        return [x for x in (ground(n, model, dropped) for n in node) if x is not None]
    if isinstance(node, dict):
        if "fqn" in node:
            fqn = node["fqn"]
            why = None
            if fqn not in model["entities"]:
                why = "no such FQN"
            elif node.get("step") not in (None, "") and not llm.step_ok(model, fqn, str(node["step"])):
                why = "no such step"
            elif node.get("quote") and not llm.quote_ok(model, fqn, node["quote"]):
                why = "quote not in entity text"
            elif node.get("quote") and node.get("step") not in (None, "") and not llm.quote_ok(model, fqn, node["quote"], str(node["step"])):
                why = "quote is in the entity but not in the cited step"
            if why:
                dropped.append({"why": why, **{k: node.get(k) for k in ("fqn", "quote", "step")}})
                return None
        out = {}
        for k, v in node.items():
            g = ground(v, model, dropped)
            if g is None and isinstance(v, dict):
                continue  # a single citation field that failed: drop the field
            out[k] = g if not isinstance(v, (str, int, float, bool)) and v is not None else v
        return out
    return node


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("task")
    ap.add_argument("--effort", default="high")
    ap.add_argument("--only", type=int, default=None)
    args = ap.parse_args()

    spec = importlib.util.spec_from_file_location(args.task, HERE / "tasks" / f"{args.task}.py")
    task = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(task)
    model = json.loads((HERE / "model.json").read_text())
    cli, system = llm.client(), llm.system_blocks()

    extras = task.batches(model) if hasattr(task, "batches") else [""]
    if args.only:
        extras = extras[: args.only]
    prompts = [task.PROMPT + ("\n\n" + x if x else "") for x in extras]
    print(f"{args.task}: {len(prompts)} call(s), model {llm.MODEL}, effort {args.effort}")

    t0 = time.time()
    # First call alone so it writes the cache; the rest read it, in parallel.
    results = [call(cli, system, prompts[0], args.effort)]
    if len(prompts) > 1:
        with ThreadPoolExecutor(max_workers=6) as pool:
            results += list(pool.map(lambda p: call(cli, system, p, args.effort), prompts[1:]))

    data: dict = {"items": []}
    usage: dict = {}
    for parsed, u in results:
        data["items"] += parsed.get("items", [])
        for k, v in parsed.items():
            if k != "items":
                data.setdefault(k, v)
        for k, v in u.items():
            if isinstance(v, int):
                usage[k] = usage.get(k, 0) + v

    dropped_cites: list = []
    raw_n = len(data["items"])
    data = ground(data, model, dropped_cites)
    # An item that declared citations and lost all of them has no grounding left.
    kept = [it for it in data["items"] if not (isinstance(it, dict) and "cites" in it and not it["cites"])]
    dropped_items = raw_n - len(kept)
    data["items"] = kept
    if hasattr(task, "post"):
        data = task.post(data, model) or data

    data["meta"] = {
        "task": args.task, "model": llm.MODEL, "effort": args.effort,
        "built_at": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime()),
        "source_hash": model["meta"]["source_hash"],
        "kept": len(data["items"]), "dropped": dropped_items,
        "citations_dropped": len(dropped_cites), "usage": usage, "seconds": round(time.time() - t0),
    }
    (HERE / "derived").mkdir(exist_ok=True)
    (HERE / "derived" / f"{args.task}.json").write_text(json.dumps(data, ensure_ascii=False, indent=1))
    (HERE / "derived" / f"{args.task}.dropped.json").write_text(json.dumps(dropped_cites, ensure_ascii=False, indent=1))
    print(f"  items kept: {len(data['items'])}  items dropped: {dropped_items}  citations dropped: {len(dropped_cites)}")
    print(f"  usage: {usage}  ({data['meta']['seconds']}s)")


if __name__ == "__main__":
    main()
