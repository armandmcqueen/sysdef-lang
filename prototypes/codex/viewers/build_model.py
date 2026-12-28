#!/usr/bin/env -S uv run --script
# /// script
# requires-python = ">=3.11"
# dependencies = ["pyyaml>=6"]
# ///
"""
Build model.json — the one data file every sysdef viewer prototype reads.

Parses the hl/ and fsl/ YAML trees next to this folder into a flat, joined
model: every named entity (unit, actor, requirement, data, behavior, config)
with its text per layer, every reference with the sentence it sits in,
behaviors split into numbered steps, and the literal tokens (backticked code
names, numbers with units, file/crate mentions, legacy/experimental markers)
that the index-style viewers need.

Nothing here interprets meaning: it is parsing and pattern matching only.

Usage:
  uv run build_model.py            # writes model.json, prints a summary
  uv run build_model.py --check    # also exit non-zero on unresolved references
"""

import hashlib
import json
import re
import sys
import time
from pathlib import Path

import yaml

HERE = Path(__file__).resolve().parent
SYSDEF = HERE.parent
OUT = HERE / "model.json"
LAYERS = ("hl", "fsl")
ENTRY_FIELDS = ("must", "must_not", "data", "behavior", "config")

REF = re.compile(r"\[([A-Za-z][\w.-]*)\]")
STEP_LINK = re.compile(r"\[([A-Za-z][\w.-]*)\]\s+steps?\s+(\d+)")
BACKTICK = re.compile(r"`([^`\n]{1,80})`")
NUMBER = re.compile(
    r"\b(\d[\d,.]*(?:\s|-)?(?:ms|s|secs?|seconds?|minutes?|hours?|days?|KiB|MiB|GiB|KB|MB|GB|bytes?|"
    r"tokens?|%|percent|retries|attempts|times|lines?|characters?|chars?|items?|entries|results?|threads?|turns?))(?![\w])"
)
# Paths keep a leading ~, $VAR or %VAR% so `~/.codex/config.toml` is not cut to `/.codex/...`.
RS_FILE = re.compile(r"(?:~|\$\w+|%\w+%)?[\w/\\\-.*<>]+\.(?:rs|ts|js|py|toml|json|jsonl|md|sbpl|lark|yaml|sqlite)\b")
# "crate `a`", "crates `a`, `b` and `c`": every backticked name in the list that follows.
CRATE_LIST = re.compile(r"[Cc]rates?\s+((?:`[^`]+`(?:\s*(?:,|and|or|/|\+)\s*|\s+)?)+)")
STRATA = [
    ("legacy", re.compile(r"\b(legacy|older|deprecated|no longer|alias(?:es)?|stale|formerly|used to)\b", re.I)),
    ("experimental", re.compile(r"\b(experimental|unstable|preview)\b", re.I)),
    ("versioned", re.compile(r"\b(V[1-4]|v[1-4])\b")),
    ("feature-gated", re.compile(r"(feature\s+`[^`]+`|feature[- ]gated|feature flag|behind a flag)", re.I)),
]


def norm(s: str) -> str:
    return re.sub(r"\s+", " ", s or "").strip()


def sentences(text: str) -> list[str]:
    """Rough sentence split, good enough to show context around a match."""
    flat = norm(text)
    parts = re.split(r"(?<=[.!?;])\s+(?=[A-Z\[`(\"'])", flat)
    return [p for p in parts if p]


def first_sentence(text: str) -> str:
    s = sentences(text)
    return s[0] if s else ""


def parse_steps(text: str) -> dict:
    """Split a behavior's prose into intro + numbered steps (+ lettered sub-steps).

    A step starts at a line beginning with `N.`; a sub-step at an indented `a.`
    Everything else continues the current step. Text is kept verbatim (whitespace
    collapsed) so quotes from it still match the source.
    """
    intro, steps, cur, sub = [], [], None, None
    for line in text.splitlines():
        m = re.match(r"^(\s*)(\d+)\.\s+(.*)$", line)
        ms = re.match(r"^(\s+)([a-z])\.\s+(.*)$", line)
        if m and (cur is None or len(m.group(1)) <= cur["_indent"]):
            cur = {"n": m.group(2), "text": m.group(3), "sub": [], "_indent": len(m.group(1))}
            steps.append(cur)
            sub = None
        elif ms and cur is not None:
            sub = {"n": ms.group(2), "text": ms.group(3)}
            cur["sub"].append(sub)
        elif cur is None:
            intro.append(line)
        else:
            # A "- " line inside a step is a bullet: keep it on its own line so viewers can
            # render a list. Everything else is a wrapped continuation of the current line.
            sep = "\n" if re.match(r"^\s*-\s+", line) else " "
            tgt = sub if sub is not None else cur
            tgt["text"] += sep + line.strip()
    def tidy(t):
        return "\n".join(norm(part) for part in t.split("\n"))
    for s in steps:
        s.pop("_indent")
        s["text"] = tidy(s["text"])
        for x in s["sub"]:
            x["text"] = tidy(x["text"])
    return {"intro": norm("\n".join(intro)), "steps": steps}


def entry_text(e, key: str | None = None) -> str:
    """All prose inside a data/config/requirement entry, as one string.

    Descriptions are kept bare; types, defaults and fields keep their key as a
    label so the text still reads sensibly when shown as a sentence.
    """
    if isinstance(e, dict):
        return "\n".join(entry_text(v, k) for k, v in e.items() if k != "fields" or v) if e else ""
    if e is None:
        return ""
    v = str(e).lower() if isinstance(e, bool) else str(e)
    return v if key in (None, "description") else f"{key}: {v}"


def shape_entry(e):
    """Normalize a data/config entry (string, or mapping with description/type/fields/default)."""
    if isinstance(e, dict):
        out = {}
        for k in ("description", "type", "default"):
            if k in e:
                out[k] = e[k] if isinstance(e[k], (str, int, float)) and not isinstance(e[k], bool) else json.dumps(e[k])
        if e.get("fields"):
            out["fields"] = {fn: shape_entry(f) for fn, f in e["fields"].items()}
        return out
    return {"description": "" if e is None else str(e)}


def key_lines(path: Path) -> dict:
    """Map 'a/b/c' key paths to 1-based line numbers, from the YAML node tree."""
    lines = {}

    def walk(node, prefix):
        if isinstance(node, yaml.MappingNode):
            for k, v in node.value:
                p = f"{prefix}/{k.value}" if prefix else str(k.value)
                lines[p] = k.start_mark.line + 1
                walk(v, p)

    walk(yaml.compose(path.read_text()), "")
    return lines


entities: dict[str, dict] = {}
refs: list[dict] = []
bad_brackets: list[dict] = []
pending_refs: list[tuple] = []  # resolved after all names are known
problems: list[str] = []
findings: list[str] = []


def ent(fqn: str, kind: str, owner: str | None) -> dict:
    e = entities.setdefault(fqn, {"fqn": fqn, "name": fqn.rsplit(".", 1)[-1], "kind": kind, "owner": owner, "layers": {}})
    if e["kind"] != kind:
        # Same name, different kind across layers (e.g. an HL requirement that the
        # FSL describes as a behavior). Legal in v0.3; each layer keeps its own kind.
        findings.append(f"{fqn} is a {e['kind']} in one layer and a {kind} in the other")
    return e


def scan(layer: str, src: str, field: str, text: str, step: str | None = None, path: str | None = None):
    """Queue one piece of prose for matching. `path` says where inside a data/config
    entry it sits ("description", "type", "default", "fields.a.b"), so a match is never
    shown with a neighbouring field's text."""
    pending_refs.append((layer, src, field, str(text), step, path))


field_names: list[dict] = []
defaults: list[dict] = []


def scan_entry(layer: str, src: str, kind: str, e, path: str = ""):
    """Scan a data/config entry piece by piece instead of as one flattened string."""
    def p(part):
        return f"{path}.{part}" if path else part
    if isinstance(e, dict):
        if e.get("description") is not None:
            scan(layer, src, kind, e["description"], path=p("description"))
        if e.get("type") is not None:
            scan(layer, src, kind, e["type"], path=p("type"))
        if "default" in e:
            dv = str(e["default"]).lower() if isinstance(e["default"], bool) else str(e["default"])
            scan(layer, src, kind, dv, path=p("default"))
            defaults.append({"src": src, "layer": layer, "path": p("default"), "value": dv})
        for fn, f in (e.get("fields") or {}).items():
            field_names.append({"src": src, "layer": layer, "path": p(f"fields.{fn}"), "name": str(fn)})
            scan_entry(layer, src, kind, f, p(f"fields.{fn}"))
    elif e is not None:
        scan(layer, src, kind, e, path=path or "description")


def walk_unit(layer: str, fqn: str, u: dict, owner: str | None, file: str, lines: dict, kpath: str):
    e = ent(fqn, "unit", owner)
    L = {
        "file": file,
        "line": lines.get(kpath, 1) if kpath else 1,
        "description": (u.get("description") or "").strip(),
        "external": bool(u.get("external")),
        "connects_to": [{"target": t, "text": norm(d or "")} for t, d in (u.get("connects_to") or {}).items()],
        "components": [], "actors": [], "must": [], "must_not": [], "data": [], "behavior": [], "config": [],
    }
    L["kind"] = "unit"
    e["layers"][layer] = L
    L["text"] = "\n".join([L["description"]] + [c["text"] for c in L["connects_to"]])
    scan(layer, fqn, "description", L["description"])
    for c in L["connects_to"]:
        refs.append({"src": fqn, "layer": layer, "target": c["target"], "via": "connects_to", "field": "connects_to", "sentence": c["text"]})
        scan(layer, fqn, "connects_to", c["text"])

    def kp(*parts):
        return "/".join([p for p in [kpath, *parts] if p])

    for a, body in (u.get("actors") or {}).items():
        afq = f"{fqn}.{a}"
        ae = ent(afq, "actor", fqn)
        desc = body if isinstance(body, str) else (body or {}).get("description", "")
        conns = [] if isinstance(body, str) else [{"target": t, "text": norm(d or "")} for t, d in ((body or {}).get("connects_to") or {}).items()]
        ae["layers"][layer] = {"kind": "actor", "file": file, "line": lines.get(kp("actors", a), 1), "description": desc.strip(), "connects_to": conns,
                               "text": "\n".join([desc] + [c["text"] for c in conns])}
        L["actors"].append(afq)
        scan(layer, afq, "description", desc)
        for c in conns:
            refs.append({"src": afq, "layer": layer, "target": c["target"], "via": "connects_to", "field": "connects_to", "sentence": c["text"]})

    for f in ENTRY_FIELDS:
        for k, body in (u.get(f) or {}).items():
            kfq = f"{fqn}.{k}"
            ke = ent(kfq, f, fqn)
            text = entry_text(body).strip()
            layer_rec = {"kind": f, "file": file, "line": lines.get(kp(f, k), 1), "text": text}
            if f == "behavior":
                layer_rec.update(parse_steps(text))
                scan(layer, kfq, "behavior", layer_rec["intro"])
                for s in layer_rec["steps"]:
                    scan(layer, kfq, "behavior", s["text"], s["n"])
                    for x in s["sub"]:
                        scan(layer, kfq, "behavior", x["text"], f"{s['n']}{x['n']}")
            else:
                if f in ("data", "config"):
                    layer_rec["entry"] = shape_entry(body)
                    scan_entry(layer, kfq, f, body)
                else:
                    scan(layer, kfq, f, text)
            ke["layers"][layer] = layer_rec
            L[f].append(kfq)

    for c, body in (u.get("components") or {}).items():
        cfq = f"{fqn}.{c}"
        L["components"].append(cfq)
        if body is None:
            ent(cfq, "unit", fqn)  # own file; filled in when that file is read
        else:
            walk_unit(layer, cfq, body, fqn, file, lines, kp("components", c))


def main() -> None:
    hasher = hashlib.sha256()
    nfiles = 0
    for layer in LAYERS:
        for p in sorted((SYSDEF / layer).rglob("*.yaml")):
            nfiles += 1
            raw = p.read_text()
            hasher.update(p.relative_to(SYSDEF).as_posix().encode() + b"\0" + raw.encode())
            u = yaml.safe_load(raw)
            fqn = u.get("system") or u.get("component")
            owner = fqn.rsplit(".", 1)[0] if "." in fqn else None
            walk_unit(layer, fqn, u, owner, p.relative_to(SYSDEF).as_posix(), key_lines(p), "")

    # Resolve prose references now that every name is known.
    tokens, numbers, files, crates, strata, step_links = [], [], [], [], [], []
    all_sentences = []  # every sentence the scan saw, so viewers never re-implement the split
    for layer, src, field, text, step, path in pending_refs:
        for sent in sentences(text):
            all_sentences.append({"src": src, "layer": layer, "sentence": sent, **({"step": step} if step else {}), **({"path": path} if path else {})})
            for m in REF.finditer(sent):
                t = m.group(1)
                if t in entities:
                    refs.append({"src": src, "layer": layer, "target": t, "via": "prose", "field": field, "sentence": sent, **({"step": step} if step else {}), **({"path": path} if path else {})})
                else:
                    bad_brackets.append({"src": src, "layer": layer, "text": m.group(0), "sentence": sent})
            for m in STEP_LINK.finditer(sent):
                if m.group(1) in entities:
                    step_links.append({"src": src, "layer": layer, "src_step": step, "target": m.group(1), "target_step": m.group(2), "sentence": sent})
            base = {"src": src, "layer": layer, "sentence": sent, **({"step": step} if step else {}), **({"path": path} if path else {})}
            for m in BACKTICK.finditer(sent):
                tokens.append({**base, "token": m.group(1)})
            for m in NUMBER.finditer(BACKTICK.sub(" ", sent)):
                numbers.append({**base, "value": m.group(1)})
            for m in RS_FILE.finditer(sent):
                if "/" in m.group(0) or "\\" in m.group(0) or m.group(0).endswith(".rs"):
                    files.append({**base, "file": m.group(0)})
            for m in CRATE_LIST.finditer(sent):
                for name in BACKTICK.findall(m.group(1)):
                    if "/" not in name and not name.startswith("-"):
                        crates.append({**base, "crate": name})
            for name, rx in STRATA:
                m = rx.search(sent)
                if m:
                    strata.append({**base, "stratum": name, "trigger": m.group(0)})

    for r in refs:
        if r["target"] not in entities:
            problems.append(f"unresolved reference {r['target']} (in {r['src']})")
    for fqn, e in entities.items():
        if not e["layers"]:
            problems.append(f"{fqn}: listed under components but has no file in either layer")

    kinds: dict[str, dict[str, int]] = {}
    for e in entities.values():
        for layer, rec in e["layers"].items():
            kinds.setdefault(layer, {}).setdefault(rec["kind"], 0)
            kinds[layer][rec["kind"]] += 1

    model = {
        "meta": {
            "system": "Codex",
            "source_hash": hasher.hexdigest()[:16],
            "built_at": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime()),
            "files": nfiles,
            "names": len(entities),
            "references": len(refs),
            "kinds": kinds,
            "problems": problems,
            "findings": findings,
        },
        "entities": entities,
        "refs": refs,
        "step_links": step_links,
        "bad_brackets": bad_brackets,
        "tokens": tokens,
        "numbers": numbers,
        "files": files,
        "crates": crates,
        "strata": strata,
        "sentences": all_sentences,
        "field_names": field_names,
        "defaults": defaults,
    }
    OUT.write_text(json.dumps(model, ensure_ascii=False))
    print(f"files: {nfiles}  names: {len(entities)}  references: {len(refs)}  hash: {model['meta']['source_hash']}")
    for layer, k in kinds.items():
        print(f"  {layer}: {k}")
    print(f"  step links: {len(step_links)}  backticked tokens: {len(tokens)}  numbers: {len(numbers)}  "
          f"files: {len(files)}  crates: {len(crates)}  strata sentences: {len(strata)}  "
          f"field names: {len(field_names)}  defaults: {len(defaults)}")
    print(f"  brackets that are not references: {len(bad_brackets)}")
    print(f"  findings: {findings or 'none'}")
    print(f"  problems: {problems or 'none'}")
    print(f"wrote {OUT} ({OUT.stat().st_size // 1024} KB)")
    if "--check" in sys.argv and problems:
        sys.exit(1)


if __name__ == "__main__":
    main()
