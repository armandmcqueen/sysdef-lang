# Sysdef viewers: eighteen ways to read the Codex sysdef

Prototypes that each present the same sysdef (the Codex model in `../hl/` and `../fsl/`)
in a different way, to find out what makes a sysdef readable. They are specific to this
model for now; everything reads one generated file, `model.json`, which is the part most
likely to become generic tooling.

Plan, with each prototype's thesis and design:
`PLAN.md`

## Package facts

| | |
|---|---|
| Maturity | Experimental prototypes |
| Consumed via | A local server and a browser; one CLI |
| Storage owned | None (generated files in this folder) |
| External services | Anthropic API, for `derive.py` and the "Ask the tree" page |
| Tests | `test_grounding.py` (the citation check); no others |

## Run it

```
cd <this folder>
uv run serve.py --detach      # prints the URL; --status / --stop manage it
```

The launcher at `/` lists all eighteen with the claim each one is testing. The port is one the OS picks; `--port N` fixes it.

The CLI (prototype 12) needs no server: `uv run sysdef.py --help`.

## The one rule

Everything a page shows is one of three things, labelled where it is not obvious:

- **source** — the YAML's own words and structure;
- **computed** — counts, backlinks, orderings and pattern matches, showing what matched;
- **read by an LLM** — a claim an LLM made from the text, always with a verbatim quote
  that `derive.py` verified is in the cited entity (and in the cited step, when there is one).

Only the sysdef is input. Where something cannot be extracted, the page shows the gap.
The quote check proves the words are there; it does not prove the claim follows from them,
which is why the quote is always on screen.

## Rebuild

```
uv run build_model.py          # YAML -> model.json (must match sysdef-lang's check.py totals)
uv run derive.py <task>        # tasks/<task>.py -> derived/<task>.json  (LLM; costs money)
uv run test_grounding.py       # the citation check keeps real quotes and rejects fakes
uv run gen_p12_page.py         # re-capture the CLI examples for p12-cli.html
```

Derived files record the sysdef hash they were built from; pages flag them as stale when
the sysdef changes. Tasks: `sequences`, `continuations`, `route_joins`, `requirements`,
`nouns`, `policy`, `scenarios`, `problems`, `essay`, `roles`.

## Files

- `build_model.py` — the loader. Parsing and pattern matching only; no interpretation.
- `common.js`, `common.css` — shared rendering: sysdef prose, reference chips, the source
  side panel, the three labels.
- `derive.py`, `llm.py` — LLM precompute and the grounding check.
- `serve.py`, `ask.py` — the server and the live question endpoint.
- `pNN-*.html` — one page per prototype. `sysdef.py` — the CLI.
- `BUILD_GUIDE.md` — the contract for building or reviewing a prototype, with the
  `model.json` schema.
