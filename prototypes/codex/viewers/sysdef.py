#!/usr/bin/env -S uv run --script
# /// script
# requires-python = ">=3.11"
# dependencies = ["typer>=0.12", "rich>=13"]
# ///
"""
sysdef — look things up in the Codex sysdef from a terminal (prototype P12).

Reads model.json next to this file (built by build_model.py). Every line it
prints is either the sysdef's own words or a mechanical result (a match, a
backlink, a shortest path). Nothing is summarised or interpreted; text cut to
its first sentence ends with "…".

Usage:
  uv run sysdef.py show Approvals                  # what is this?
  uv run sysdef.py show Turn --depth 1             # ...and its child units
  uv run sysdef.py find approval_policy            # where is this mentioned?
  uv run sysdef.py refs Approvals                  # what does it reference?
  uv run sysdef.py backrefs Sandbox                # what references it?
  uv run sysdef.py path Tui Sandbox                # shortest chain of references
  uv run sysdef.py steps attempt-with-escalation   # a behavior's numbered steps

Names accept a short suffix (`Approvals` = `Codex.Safety.Approvals`); case and
`-` vs `_` do not matter, and a config entry also answers to its real key
(`approval_policy`). An ambiguous name lists the candidates and exits 2; an
unknown name exits 1.
"""

import difflib
import json
import re
import sys
from collections import deque
from pathlib import Path

import typer
from rich.console import Console
from rich.text import Text

HERE = Path(__file__).resolve().parent
LAYERS = ("fsl", "hl")  # preference order: the detailed layer first
ENTRY_FIELDS = ("must", "must_not", "data", "behavior", "config")
KIND_STYLE = {
    "unit": "bold cyan", "actor": "bold magenta", "must": "green", "must_not": "red",
    "data": "yellow", "behavior": "blue", "config": "magenta",
}
REF = re.compile(r"\[([A-Za-z][\w.-]*)\]")
CONFIG_KEY = re.compile(r"\bKeys?\s+`([^`]+)`")  # "Key `approval_policy`" in a config entry

app = typer.Typer(add_completion=False, no_args_is_help=True, help=__doc__.split("\n\n")[0].strip())
out = Console(highlight=False)
err = Console(stderr=True, highlight=False, soft_wrap=True)

M = json.loads((HERE / "model.json").read_text())
E = M["entities"]
REFS = M["refs"]


# ---------- text helpers ----------

def norm(s) -> str:
    return re.sub(r"\s+", " ", s or "").strip()


def sentences(text: str) -> list[str]:
    """Rough sentence split for display. Unlike build_model.py it does not split on `;`."""
    parts = re.split(r"(?<=[.!?])\s+(?=[A-Z\[`(\"'])", norm(text))
    return [p for p in parts if p]


def first_sentence(text: str) -> str:
    """First sentence, ending with " …" when the text goes on."""
    s = sentences(text)
    if not s:
        return ""
    return s[0] + (" …" if len(s) > 1 else "")


def paragraphs(text: str) -> list[str]:
    """Full prose as paragraphs. The YAML mixes block styles: blank lines mark
    paragraphs where they exist; otherwise newlines do, unless the lines are
    short (hard-wrapped text). A line starting with "- " is always its own."""
    text = (text or "").strip()
    if re.search(r"\n\s*\n", text):
        blocks = re.split(r"\n\s*\n", text)
    elif max((len(l) for l in text.split("\n")), default=0) > 100:
        blocks = text.split("\n")
    else:
        blocks = [text]
    paras: list[str] = []
    for b in blocks:
        cur: list[str] = []
        for l in b.split("\n"):
            if l.lstrip().startswith("- ") and cur:
                paras.append(norm(" ".join(cur)))
                cur = []
            cur.append(l)
        paras.append(norm(" ".join(cur)))
    return [x for x in paras if x]


def short(fqn: str) -> str:
    return fqn[len("Codex."):] if fqn.startswith("Codex.") else fqn


def fold(s: str) -> str:
    """Name comparison ignores case and treats `-` and `_` as the same."""
    return s.lower().replace("_", "-")


def prose(text: str, style: str = "") -> Text:
    """Sysdef prose with `[Codex.A.B]` references shown as `[A.B]`, highlighted."""
    t, pos = Text(style=style), 0
    for m in REF.finditer(text):
        t.append(text[pos:m.start()])
        if m.group(1) in E:
            t.append(f"[{short(m.group(1))}]", style="cyan")
        else:
            t.append(m.group(0))
        pos = m.end()
    t.append(text[pos:])
    return t


def line(*parts, indent: int = 0, hang: int = 2) -> None:
    """Print one record built from str / (str, style) / Text parts (never parsed as markup).

    Piped: one line per record, however long. On a terminal: wrapped at the
    console width, continuation lines indented `hang` columns past `indent`.
    """
    t = Text()
    for p in parts:
        if isinstance(p, Text):
            t.append_text(p)
        elif isinstance(p, tuple):
            t.append(p[0], style=p[1])
        else:
            t.append(p)
    if not out.is_terminal:
        out.print(Text(" " * indent).append_text(t), soft_wrap=True)
        return
    rows = t.wrap(out, max(out.width - indent - hang, 30))
    for i, row in enumerate(rows):
        out.print(Text(" " * (indent + (hang if i else 0))).append_text(row), soft_wrap=True)


def name_part(fqn: str, label: str | None = None) -> tuple[str, str]:
    return (label or short(fqn), KIND_STYLE.get(kind(fqn), ""))


def kind_part(k: str) -> tuple[str, str]:
    return (f" ({k.replace('_', ' ')})", "dim")


# ---------- model helpers ----------

def rec(fqn: str, layer: str | None = None) -> dict | None:
    layers = E[fqn]["layers"]
    if layer:
        return layers.get(layer)
    return next((layers[l] for l in LAYERS if l in layers), None)


def layer_of(fqn: str, layer: str | None = None) -> str | None:
    layers = E[fqn]["layers"]
    if layer:
        return layer if layer in layers else None
    return next((l for l in LAYERS if l in layers), None)


def kind(fqn: str) -> str:
    """Kind in the preferred layer: a name can be a requirement in HL and a behavior in FSL."""
    return rec(fqn)["kind"]


def is_unit(fqn: str) -> bool:
    return kind(fqn) in ("unit", "actor")


def is_behavior(fqn: str) -> bool:
    return any(r["kind"] == "behavior" for r in E[fqn]["layers"].values())


def unit_of(fqn: str) -> str:
    """The unit (or actor) that owns this entity; itself if it is one."""
    while not is_unit(fqn) and E[fqn]["owner"]:
        fqn = E[fqn]["owner"]
    return fqn


def entries_of(unit: str) -> list[str]:
    """Every requirement / data / behavior / config entry a unit owns, in any layer."""
    seen: list[str] = []
    for r in E[unit]["layers"].values():
        for f in ENTRY_FIELDS:
            for x in r.get(f, []):
                if x not in seen:
                    seen.append(x)
    return seen


def lead_text(r: dict) -> str:
    """The prose a record leads with. Empty for a data/config entry with no description
    (its flattened type/default text is not a description)."""
    if r.get("entry") is not None:
        return r["entry"].get("description") or ""
    steps_ = r.get("steps") or []
    return r.get("description") or r.get("intro") or (steps_[0]["text"] if steps_ else r["text"])


def blurb(fqn: str) -> str:
    return first_sentence(lead_text(rec(fqn)))


def config_keys() -> dict[str, list[str]]:
    """Real config keys named in an entry's own text ("Key `approval_policy`") → the entries."""
    keys: dict[str, list[str]] = {}
    for f, e in E.items():
        for r in e["layers"].values():
            if r["kind"] == "config":
                for k in CONFIG_KEY.findall(r["entry"].get("description") or ""):
                    if f not in keys.setdefault(k, []):
                        keys[k].append(f)
    return keys


KEYS = config_keys()


# ---------- name resolution ----------

def shortest_arg(fqn: str) -> str:
    """The shortest suffix that names this entity alone; the full name if no suffix does."""
    parts = fqn.split(".")
    for i in range(len(parts) - 1, 0, -1):
        suf = ".".join(parts[i:])
        if sum(1 for f in E if fold(f) == fold(suf) or fold(f).endswith("." + fold(suf))) == 1:
            return suf
    return fqn


def resolve(name: str, prefer: tuple = ()) -> str:
    """Exact full name, else a dot-suffix (`Approvals`, `Safety.Approvals`) or a config key.

    `prefer` is an ordered list of predicates: candidates passing an earlier one
    win (so `steps` looks among behaviors first). Exits 2 when several names
    still match, 1 when none does.
    """
    if name in E:
        return name
    n = fold(name)
    tiers = [
        [f for f in E if f.endswith("." + name)],  # exact spelling first
        [f for f in E if fold(f) == n or fold(f).endswith("." + n)]
        + [f for k, fs in KEYS.items() if fold(k) == n for f in fs],
    ]
    tiers = [list(dict.fromkeys(t)) for t in tiers]
    for want in (*prefer, None):
        for hits in tiers:
            if want:
                hits = [h for h in hits if want(h)]
            if len(hits) == 1:
                return hits[0]
            if hits:
                ambiguous(name, hits)
    unknown(name)


def ambiguous(name: str, hits: list[str]) -> None:
    args = {h: shortest_arg(h) for h in sorted(hits)}
    how = "Use the full name" if any(a == h for h, a in args.items()) else "Use a longer name"
    err.print(Text(f"'{name}' is ambiguous: {len(hits)} names match. {how}:"))
    argv = sys.argv[1:]
    for h, a in args.items():
        cmd = [a if x == name else x for x in argv] if name in argv else [a]
        err.print(Text(f"  uv run sysdef.py {' '.join(cmd)}").append(f"    # {h} ({kind(h).replace('_', ' ')})", style="dim"))
    raise typer.Exit(2)


def unknown(name: str) -> None:
    err.print(Text(f"No name in the sysdef matches '{name}'."))
    n = fold(name)
    by_name: dict[str, list[str]] = {}
    for f in E:
        by_name.setdefault(fold(E[f]["name"]), []).append(f)
        by_name.setdefault(fold(short(f)), []).append(f)
    close = [f for k in difflib.get_close_matches(n, list(by_name), n=6, cutoff=0.7) for f in by_name[k]]
    close += sorted((f for f in E if n in fold(f)), key=len)
    close = list(dict.fromkeys(close))[:8]
    if close:
        err.print(Text("Did you mean:"))
        for h in close:
            err.print(Text(f"  {h}  ({kind(h).replace('_', ' ')})"))
    err.print(Text(f"To search the prose instead: uv run sysdef.py find {name}"))
    raise typer.Exit(1)


# ---------- entry lines ----------

def fmt_default(v) -> str:
    return json.dumps(v) if isinstance(v, (bool, int, float)) else str(v)


def entry_line(label: str, style: str, entry: dict, text: str, indent: int,
               prefix: tuple = (), suffix: tuple = (), hang: int = 2) -> None:
    """`name: type = default — first sentence`, omitting the parts that do not exist."""
    parts: list = [*prefix, (label, style)]
    if entry.get("type") is not None:
        parts += [": ", (norm(str(entry["type"])), "italic")]
    if entry.get("default") is not None:
        parts += [" = ", (norm(fmt_default(entry["default"])), "bold")]
    fs = first_sentence(text)
    if fs:
        parts += [(" — ", "dim"), prose(fs)]
    line(*parts, *suffix, indent=indent, hang=hang)


def field_lines(entry: dict, indent: int, full: bool = False) -> None:
    for k, v in (entry.get("fields") or {}).items():
        v = v if isinstance(v, dict) else {"description": str(v)}
        if full:
            entry_line("." + k, "", v, "", indent)
            if v.get("description"):
                line(prose(norm(v["description"])), indent=indent + 4, hang=0)
        else:
            entry_line("." + k, "", v, v.get("description") or "", indent)
        field_lines(v, indent + 2, full)


def where(r: dict, layer: str) -> tuple[str, str]:
    return (f"  [{layer}] {r['file']}:{r['line']}", "dim")


# ---------- show ----------

def show_unit(fqn: str, layer: str | None, depth: int, indent: int = 0, top: bool = True) -> None:
    lay = layer_of(fqn, layer)
    if not lay:
        line(name_part(fqn, fqn), (f"  not in the {layer.upper()} layer", "dim"), indent=indent)
        return
    r = E[fqn]["layers"][lay]
    others = [l for l in E[fqn]["layers"] if l != lay]
    tag = " external" if r.get("external") else ""
    line(name_part(fqn, fqn), kind_part(r["kind"] + tag), where(r, lay),
         (f"  (also in {', '.join(others)}: --layer {others[0]})" if others else "", "dim"), indent=indent)
    if top:  # the unit that was asked for gets its whole description
        for para in paragraphs(r.get("description")):
            line(prose(para), indent=indent + 2, hang=0)
    elif r.get("description"):
        line(prose(first_sentence(r["description"])), indent=indent + 2, hang=0)
    for field in ENTRY_FIELDS:
        for x in r.get(field, []):
            xr = E[x]["layers"].get(lay) or rec(x)
            steps_ = xr.get("steps") or []
            entry_line(E[x]["name"], KIND_STYLE.get(field, ""), xr.get("entry") or {}, lead_text(xr), indent + 2,
                       prefix=((f"{field.replace('_', ' '):9}", "dim"),),
                       suffix=((f"  ({len(steps_)} steps)", "dim"),) if steps_ else (), hang=11)
            field_lines(xr.get("entry") or {}, indent + 13)
    kids = r.get("components", []) + r.get("actors", [])
    if kids and depth <= 0:
        line(("parts    ", "dim"), ", ".join(E[k]["name"] for k in kids), indent=indent + 2, hang=9)
    for c in r.get("connects_to", []):
        line(("connects ", "dim"), ("→ ", "dim"), name_part(c["target"]), (" — ", "dim"), prose(norm(c["text"])),
             indent=indent + 2, hang=11)
    if depth > 0:
        for k in kids:
            out.print()
            show_unit(k, layer, depth - 1, indent + 2, top=False)


def show_entry(fqn: str, layer: str | None) -> None:
    layers = [l for l in LAYERS if l in E[fqn]["layers"] and (not layer or l == layer)]
    if not layers:
        line(name_part(fqn, fqn), (f"  not in the {layer.upper()} layer", "dim"))
        return
    for i, lay in enumerate(layers):
        r = E[fqn]["layers"][lay]
        if i:
            out.print()
        line(name_part(fqn, fqn), kind_part(r["kind"]), where(r, lay))
        entry = r.get("entry")
        if r.get("steps") is not None:
            print_steps(r, 2)
        elif entry is not None:
            if entry.get("type") is not None:
                line(("type     ", "dim"), (norm(str(entry["type"])), "italic"), indent=2, hang=9)
            if entry.get("default") is not None:
                line(("default  ", "dim"), (norm(fmt_default(entry["default"])), "bold"), indent=2, hang=9)
            for para in paragraphs(entry.get("description")):
                line(prose(para), indent=2, hang=0)
            field_lines(entry, 2, full=True)
        else:
            line(prose(norm(r["text"])), indent=2, hang=0)


def print_steps(r: dict, indent: int) -> None:
    if r.get("intro"):
        line(prose(norm(r["intro"])), indent=indent, hang=0)
    if not r.get("steps"):
        if not r.get("intro"):
            line(prose(norm(r["text"])), indent=indent, hang=0)
        line(("(the sysdef gives this behavior no numbered steps)", "dim"), indent=indent)
    for s in r.get("steps") or []:
        line((f"{s['n']:>2}. ", "bold"), prose(s["text"]), indent=indent, hang=4)
        for sub in s.get("sub", []):
            line((f"{sub['n']}. ", "bold"), prose(sub["text"]), indent=indent + 6, hang=3)


@app.command()
def show(
    name: str,
    depth: int = typer.Option(0, "--depth", help="Also show child units, this many levels down."),
    layer: str = typer.Option(None, "--layer", help="hl or fsl. Default: fsl where it exists, else hl."),
):
    """What is this? A unit at a glance, or one entry in full."""
    if layer not in (None, "hl", "fsl"):
        err.print(Text("--layer must be hl or fsl"))
        raise typer.Exit(2)
    fqn = resolve(name)
    if is_unit(fqn):
        show_unit(fqn, layer, depth)
    else:
        show_entry(fqn, layer)


# ---------- find ----------

def segments(r: dict):
    """A record's prose as (place, text) pieces, so a hit can say where it sits."""
    if r.get("description"):
        yield "description", r["description"]
    for c in r.get("connects_to", []):
        yield f"connects_to {short(c['target'])}", c["text"]
    if r.get("steps") is not None:
        if r.get("intro"):
            yield "intro", r["intro"]
        for s in r["steps"]:
            yield f"step {s['n']}", s["text"]
            for sub in s.get("sub", []):
                yield f"step {s['n']}{sub['n']}", sub["text"]
        if not r["steps"] and not r.get("intro"):
            yield "", r["text"]
    elif r.get("entry") is not None:
        def walk(entry, pre):
            if entry.get("description"):
                yield pre, entry["description"]
            for k, v in (entry.get("fields") or {}).items():
                if isinstance(v, dict):
                    yield from walk(v, f"{pre}.{k}" if pre else f".{k}")
        yield from walk(r["entry"], "")
    elif "description" not in r:
        yield "", r["text"]


def field_names(entry: dict, pre: str = ""):
    for k, v in (entry.get("fields") or {}).items():
        yield f"{pre}.{k}", v if isinstance(v, dict) else {}
        if isinstance(v, dict):
            yield from field_names(v, f"{pre}.{k}")


def highlight(t: Text, rx: re.Pattern) -> Text:
    for m in rx.finditer(t.plain):
        t.stylize("bold underline", m.start(), m.end())
    return t


@app.command()
def find(
    words: list[str] = typer.Argument(..., metavar="TEXT...", help="Text to look for; several words need no quotes."),
    limit: int = typer.Option(40, "--limit", help="Most sentences to print (0 = all)."),
):
    """Where is this mentioned? Matching names first, then matching sentences."""
    text = norm(" ".join(words))
    if not text:
        err.print(Text("find needs some text to look for."))
        raise typer.Exit(2)
    # Case-insensitive, and `-` matches `_`: approval_policy finds approval-policy.
    rx = re.compile("[-_]".join(re.escape(p) for p in re.split(r"[-_]", text)), re.I)
    q = fold(text)

    by_key = {f: k for k, fs in KEYS.items() if rx.search(k) for f in fs}
    names = [f for f in E if rx.search(E[f]["name"]) or f in by_key]
    exact = lambda f: fold(E[f]["name"]) == q or fold(by_key.get(f, "")) == q
    names.sort(key=lambda f: (not exact(f), len(f), f))
    fields = []
    for f in E:
        for lay in LAYERS:
            r = E[f]["layers"].get(lay)
            if r and r.get("entry"):
                fields += [(f, lay, k, v) for k, v in field_names(r["entry"]) if rx.search(k)]
    line((f"Names matching '{text}': {len(names) + len(fields)}", "bold"), ("  (case, and - vs _, ignored)", "dim"))
    for f in names:
        r = rec(f)
        label = highlight(Text(short(f), style=KIND_STYLE.get(kind(f), "")), rx)
        prefix = [label, kind_part(kind(f))]
        if f in by_key:
            prefix += [(" key ", "dim"), highlight(Text(f"`{by_key[f]}`"), rx)]
        entry_line("", "", r.get("entry") or {}, lead_text(r), 2, prefix=tuple(prefix))
    for f, lay, k, v in fields:
        t = Text(short(f), style=KIND_STYLE.get(kind(f), "")).append_text(highlight(Text(k, style="not bold"), rx))
        entry_line("", "", v, v.get("description") or "", 2, prefix=(t, (f" (field, {lay})", "dim")))

    hits = []
    for f in E:
        for lay in LAYERS:
            r = E[f]["layers"].get(lay)
            for place, seg in segments(r) if r else ():
                hits += [(f, lay, place, s) for s in sentences(seg) if rx.search(s)]
    out.print()
    line((f"Sentences containing '{text}': {len(hits)}", "bold"))
    shown = hits if not limit else hits[:limit]
    for f, lay, place, s in shown:
        line(name_part(f), (f"  [{lay}{' ' + place if place else ''}]", "dim"), indent=2)
        line(highlight(prose(s), rx), indent=6, hang=0)
    if len(hits) > len(shown):
        line((f"… {len(hits) - len(shown)} more (--limit 0 for all)", "dim"), indent=2)
    if not names and not fields and not hits:
        raise typer.Exit(1)


# ---------- refs / backrefs ----------

def ref_place(r: dict, extra: str = "") -> str:
    return f"[{extra}{r['layer']} {r['field']}{' step ' + r['step'] if r.get('step') else ''}]"


def ref_sentence(r: dict) -> str:
    """model.json's sentence, except in data/config entries, where its sentence
    runs on into the flattened type/default/field text."""
    if r["field"] in ("data", "config"):
        tag = f"[{r['target']}]"
        for _, seg in segments(E[r["src"]]["layers"][r["layer"]]):
            for sent in sentences(seg):
                if tag in sent:
                    return sent
    return r["sentence"]


def print_refs(fqn: str, outgoing: bool) -> None:
    mine = {fqn} | (set(entries_of(fqn)) if is_unit(fqn) else set())
    key, other = ("src", "target") if outgoing else ("target", "src")
    # A unit's own entries referencing each other is not what either question asks.
    rows = [r for r in REFS if r[key] in mine and not (r[other] in mine and r[other] != fqn and r[key] != fqn)]
    rows = [r for r in rows if r[other] != r[key]]
    verb = "references" if outgoing else "is referenced by"
    scope = " (itself and its entries)" if is_unit(fqn) else ""
    line(name_part(fqn, fqn), kind_part(kind(fqn)),
         (f" {verb} {len({r[other] for r in rows})} names in {len(rows)} places{scope}", "bold"))
    if not rows:
        line(("none: the sysdef has no such reference", "dim"), indent=2)
        return
    for r in rows:
        # Which of this unit's entries the reference leaves from / lands on.
        own = "" if r[key] == fqn else f"{'from' if outgoing else 'to'} .{E[r[key]]['name']}, "
        line((" → " if outgoing else " ← ", "dim"), name_part(r[other]), kind_part(kind(r[other])),
             (f"  {ref_place(r, own)}", "dim"), indent=1, hang=5)
        line(prose(ref_sentence(r)), indent=6, hang=0)


@app.command()
def refs(name: str):
    """What does it reference? Each reference with the sentence it sits in."""
    print_refs(resolve(name), outgoing=True)


@app.command()
def backrefs(name: str):
    """What references it? Each reference with the sentence it sits in."""
    print_refs(resolve(name), outgoing=False)


# ---------- path ----------

def bfs(start: str, goal: str, directed: bool):
    """Shortest chain of references between two units.

    A reference written inside one of a unit's entries counts as that unit's
    reference, so nodes are units; each hop keeps the real reference behind it.
    """
    adj: dict[str, list] = {}
    for r in REFS:
        a, b = unit_of(r["src"]), unit_of(r["target"])
        if a == b:
            continue
        adj.setdefault(a, []).append((b, r, True))
        if not directed:
            adj.setdefault(b, []).append((a, r, False))
    prev = {start: None}
    q = deque([start])
    while q:
        u = q.popleft()
        if u == goal:
            hops = []
            while prev[u]:
                p, r, fwd = prev[u]
                hops.append((p, u, r, fwd))
                u = p
            return hops[::-1]
        for v, r, fwd in adj.get(u, []):
            if v not in prev:
                prev[v] = (u, r, fwd)
                q.append(v)
    return None


@app.command()
def path(a: str, b: str):
    """The shortest chain of references from A to B, with the sentence behind each hop."""
    fa, fb = resolve(a), resolve(b)
    ua, ub = unit_of(fa), unit_of(fb)
    for f, u in ((fa, ua), (fb, ub)):
        if f != u:
            line((f"{f} is not a unit; using the unit that owns it, {u}.", "dim"))
    if ua == ub:
        line(f"{ua}: both names are in the same unit; no references needed.")
        return
    hops, directed = bfs(ua, ub, True), True
    if hops is None:
        hops, directed = bfs(ua, ub, False), False
        if hops is None:
            line(name_part(ua, ua), " → ", name_part(ub, ub), ": ", ("no path in the sysdef", "bold"),
                 " (no chain of references connects them, in either direction)")
            raise typer.Exit(1)
        line(("No chain of references leads from ", "dim"), name_part(ua), (" to ", "dim"), name_part(ub),
             (". Ignoring direction, the shortest chain is:", "dim"))
    line(name_part(ua, ua), (f"  ({len(hops)} hop{'s' if len(hops) != 1 else ''}{'' if directed else ', direction ignored'})", "dim"))
    for p, u, r, fwd in hops:
        line(("→ " if fwd else "← ", "bold"), name_part(u, u), indent=2)
        src, tgt = r["src"], r["target"]
        plain = fwd and (src, tgt) == (p, u)  # the unit itself references the next unit: nothing to add
        line((f"{'' if plain else f'{short(src)} references {short(tgt)}  '}{ref_place(r)}", "dim"), indent=6)
        line(prose(ref_sentence(r)), indent=6, hang=0)


# ---------- steps ----------

@app.command()
def steps(behavior: str):
    """A behavior's numbered steps, then what each \\[reference] in them is."""
    fqn = resolve(behavior, prefer=(is_behavior, is_unit))
    recs = [(l, E[fqn]["layers"][l]) for l in LAYERS if l in E[fqn]["layers"] and E[fqn]["layers"][l]["kind"] == "behavior"]
    if not recs:
        err.print(Text(f"{fqn} is a {kind(fqn).replace('_', ' ')}, not a behavior."))
        if is_unit(fqn):
            bs = [x for x in entries_of(fqn) if is_behavior(x)]
            if bs:
                err.print(Text("Its behaviors:"))
                for x in bs:
                    err.print(Text(f"  uv run sysdef.py steps {shortest_arg(x)}"))
        raise typer.Exit(1)
    for lay, r in recs:
        line(name_part(fqn, fqn), kind_part("behavior"), where(r, lay))
        print_steps(r, 2)
        targets = []
        for m in REF.finditer(r["text"]):
            if m.group(1) in E and m.group(1) not in targets:
                targets.append(m.group(1))
        if targets:
            out.print()
            line(("References in these steps:", "bold"), indent=2)
            for t in targets:
                line((f"[{short(t)}]", "cyan"), kind_part(kind(t)), (" — ", "dim"), prose(blurb(t)), indent=4, hang=4)


if __name__ == "__main__":
    app()
