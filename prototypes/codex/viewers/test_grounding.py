#!/usr/bin/env -S uv run --script
# /// script
# requires-python = ">=3.11"
# dependencies = ["anthropic>=1.0"]
# ///
"""Fixture test for the grounding check: real citations survive, fakes are deleted."""
import json, sys
from pathlib import Path
HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))
import llm
from derive import ground

model = json.loads((HERE / "model.json").read_text())
B = "Codex.Core.Turn.turn-loop"
cases = {
    "real quote":            ({"fqn": B, "quote": "Drain results of async hooks that finished after the previous turn"}, True),
    "real quote, reflowed":  ({"fqn": B, "quote": "drain   results of async\nhooks that finished"}, True),
    "real quote with ref":   ({"fqn": B, "quote": "Return the last agent message to Codex.Core.Session.TaskRunner"}, True),
    "elided quote":          ({"fqn": B, "quote": "Run user-prompt-submit hooks ... emit the `UserMessage` item"}, True),
    "real step":             ({"fqn": B, "step": "4b"}, True),
    "fake FQN":              ({"fqn": "Codex.Core.Turn.does-not-exist", "quote": "anything"}, False),
    "fabricated quote":      ({"fqn": B, "quote": "The turn loop retries seven times before giving up"}, False),
    "quote from wrong unit": ({"fqn": B, "quote": "Decides who may talk to the assistant"}, False),
    "paraphrase":            ({"fqn": B, "quote": "Drains the results of asynchronous hooks"}, False),
    "fake step":             ({"fqn": B, "step": "9"}, False),
    "quote in cited step":   ({"fqn": B, "step": "5", "quote": "Return the last agent message"}, True),
    "quote in sub-step":     ({"fqn": B, "step": "4b", "quote": "Capture a step context"}, True),
    "quote in other step":   ({"fqn": B, "step": "2", "quote": "Return the last agent message"}, False),
    "too-short quote":       ({"fqn": B, "quote": "the"}, False),
}
fails = 0
for name, (cite, want) in cases.items():
    dropped = []
    out = ground({"items": [{"claim": "x", "cites": [cite]}]}, model, dropped)
    got = bool(out["items"][0]["cites"])
    ok = got == want
    fails += not ok
    print(f"{'✓' if ok else '✗'} {name:24} kept={got}  {dropped[0]['why'] if dropped else ''}")
sys.exit(1 if fails else 0)
