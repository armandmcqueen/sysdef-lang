#!/usr/bin/env -S uv run --script
# /// script
# requires-python = ">=3.11"
# dependencies = []
# ///
"""
Regenerate p12-cli.html: run each example command through sysdef.py and paste
its real output (terminal colors kept, converted to HTML) into the page.

No output on the page is written by hand; to change an example, change EXAMPLES.

Usage:
  uv run gen_p12_page.py
"""

import html
import json
import os
import re
import subprocess
from pathlib import Path

HERE = Path(__file__).resolve().parent
COLS = 124
# (anchor id, command label, what the example shows, arguments)
EXAMPLES = [
    ("show-unit", "show", "What is this? A unit: its description, one line per entry, then its connections.", "show Approvals"),
    ("show-entry", "show", "A non-unit name prints that entry in full. A config entry also answers to its real key.", "show approval_policy"),
    ("show-depth", "show", "With --depth, child units follow, indented, cut to their first sentence (… marks the cut).", "show Config --layer hl --depth 1"),
    ("find", "find", "Where is this mentioned? Names first, then sentences.", "find approval_policy"),
    ("refs", "refs", "What does it reference?", "refs Approvals"),
    ("backrefs", "backrefs", "What references it?", "backrefs Sandbox"),
    ("path", "path", "The shortest chain of references from one unit to another.", "path Tui Sandbox"),
    ("path-undirected", "path", "When no chain leads that way, direction is ignored, and the output says so.", "path TelemetryCollector Sdk"),
    ("path-none", "path", "When nothing connects them at all.", "path Stdio Tui"),
    ("steps", "steps", "A behavior's numbered steps, then what each reference in them is.", "steps attempt-with-escalation"),
    ("ambiguous", "names", "An ambiguous short name lists copyable commands for each candidate and exits 2.", "show thread"),
    ("unknown", "names", "An unknown name suggests close matches and exits 1.", "show Aprovals"),
]
SGR = re.compile(r"\x1b\[([0-9;]*)m")


def ansi_to_html(s: str) -> str:
    """Turn SGR color codes into <span class="a1 a36"> (rich resets before every styled run)."""
    out, pos, open_ = [], 0, False
    for m in SGR.finditer(s):
        out.append(html.escape(s[pos:m.start()]))
        pos = m.end()
        if open_:
            out.append("</span>")
            open_ = False
        codes = [c for c in m.group(1).split(";") if c and c != "0"]
        if codes:
            out.append(f'<span class="{" ".join("a" + c for c in codes)}">')
            open_ = True
    out.append(html.escape(s[pos:]))
    return "".join(out) + ("</span>" if open_ else "")


def main() -> None:
    env = {**os.environ, "FORCE_COLOR": "1", "COLUMNS": str(COLS), "TERM": "xterm-256color"}
    env.pop("NO_COLOR", None)
    source_hash = json.loads((HERE / "model.json").read_text())["meta"]["source_hash"]
    cards = []
    for anchor, cmd, what, args in EXAMPLES:
        p = subprocess.run(["uv", "run", "--quiet", "sysdef.py", *args.split()], cwd=HERE, env=env,
                           capture_output=True, text=True)
        body = "\n".join(l.rstrip() for l in (p.stdout + p.stderr).rstrip("\n").split("\n"))
        assert body, args
        cards.append(f'''<section class="ex" id="{anchor}">
  <div class="q"><span class="cmd">{cmd}</span>{html.escape(what)}</div>
  <pre class="term"><span class="prompt">$ uv run sysdef.py {html.escape(args)}</span>
{ansi_to_html(body)}
<span class="exit">exit {p.returncode}</span></pre>
</section>''')

    page = f'''<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>P12 · Terminal CLI</title>
<link rel="stylesheet" href="common.css">
<style>
  main {{ max-width: 1040px; margin: 0 auto; padding: 22px 28px 120px; }}
  .lead {{ font-size: 15px; line-height: 1.55; max-width: 860px; }}
  pre.term {{ font-family: var(--mono); font-size: 12.5px; line-height: 1.5; background: #1d1f23; color: #e6e3dc; padding: 12px 14px; border-radius: 7px; white-space: pre; overflow-x: auto; margin: 6px 0 0; }}
  pre.term.run {{ white-space: pre-wrap; overflow-wrap: anywhere; margin-top: 14px; }}
  pre.term .prompt {{ color: #8fd18f; font-weight: 600; }}
  pre.term .exit {{ color: #8b8f98; }}
  /* terminal styles as sysdef.py emits them: 1 bold, 2 dim, 3 italic, 4 underline, 3x colors */
  pre.term .a1 {{ font-weight: 700; }} pre.term .a2 {{ color: #8b8f98; }} pre.term .a3 {{ font-style: italic; }} pre.term .a4 {{ text-decoration: underline; }}
  pre.term .a31 {{ color: #f08a80; }} pre.term .a32 {{ color: #8fd18f; }} pre.term .a33 {{ color: #e5c76b; }}
  pre.term .a34 {{ color: #7aa7f0; }} pre.term .a35 {{ color: #d59be0; }} pre.term .a36 {{ color: #6fd0d6; }}
  .ex {{ margin-top: 26px; }}
  .ex .q {{ font-size: 14.5px; }}
  .ex .cmd {{ font-family: var(--mono); font-size: 12px; font-weight: 600; border: 1px solid var(--line); border-radius: 4px; padding: 1px 6px; margin-right: 8px; background: var(--panel); }}
  .note {{ color: var(--muted); font-size: 13px; margin-top: 8px; max-width: 860px; }}
  #stale {{ display: none; color: var(--warn); font-weight: 600; margin-top: 8px; }}
</style>
</head>
<body>
<main>
  <p class="lead">This prototype is not a page: it is <code>sysdef.py</code>, a command-line tool in this folder. Each command answers one lookup question about the sysdef. Short names work (<code>Approvals</code> for <code>Codex.Safety.Approvals</code>; case and <code>-</code> vs <code>_</code> do not matter).</p>
  <pre class="term run"><span class="prompt">$ cd {html.escape(str(HERE))}</span>
<span class="prompt">$ uv run sysdef.py --help</span></pre>
  <p class="note">Every block below is the real output of the command on its first line, as a terminal {COLS} columns wide shows it, captured from the sysdef with hash <code>{source_hash}</code>. When piped, the same commands print no color and one unwrapped line per record. To capture them again: <code>uv run gen_p12_page.py</code>. <span id="labels"></span></p>
  <p id="stale">The sysdef has changed since these outputs were captured. Run <code>uv run gen_p12_page.py</code> to refresh them.</p>
  {"".join(cards)}
</main>
<script src="common.js"></script>
<script>
(async function () {{
  await SD.load();
  SD.header("P12 · Terminal CLI", "In a terminal, the fastest way to answer a lookup is a command.", ["source", "computed"]);
  document.getElementById("labels").innerHTML = "Prose in the output is " + SD.label("source") + "; matches, back-references and paths are " + SD.label("computed") + ".";
  if (SD.model.meta.source_hash !== "{source_hash}") document.getElementById("stale").style.display = "block";
}})();
</script>
</body>
</html>
'''
    (HERE / "p12-cli.html").write_text(page)
    print(f"wrote p12-cli.html with {len(cards)} captured examples")


if __name__ == "__main__":
    main()
