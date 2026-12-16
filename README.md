# sysdef-lang

A work-in-progress language for describing software to coding agents. A person writes down what they want built, at whatever level of detail they care about, and an agent records how it will build it. Programs are trees of small YAML units that are mostly natural language, with just enough structure to name things, reference them and draw them.

This is an early design, currently version 0.3.2. Expect it to change.

## What is here

| Path | Contents |
| --- | --- |
| [SPEC.md](SPEC.md) | The working specification: layers, fields, naming rules, what was left out and why, open questions and a change log |
| [examples/fileserver](examples/fileserver) | A static file server, modeled in version 0.1 of the language |
| [examples/openclaw](examples/openclaw) | A subset of an OpenClaw-style personal assistant gateway, modeled in version 0.3 |
| [cmd/sysdef](cmd/sysdef) | The `sysdef` command: one binary holding every tool |

Each example has two trees. `hl/` is the high-level layer, which holds the human's intent. `fsl/` is the layer the agent writes, which holds implementation decisions.

## The three layers

| Layer | Written by | Holds |
| --- | --- | --- |
| HL | The human | Durable intent |
| FSL | The agent | Implementation decisions, for the human to review |
| IL | The agent | Code, which is disposable |

## The sysdef command

One Go binary. Download it for macOS, Linux or Windows from the [releases page](https://github.com/armandmcqueen/sysdef-lang/releases), or build it with `go build ./cmd/sysdef`.

To cut a release, set `VERSION`, then push the matching tag (`v0.3.2`); the `release` workflow builds every platform with goreleaser and publishes them.

| Command | What it does |
| --- | --- |
| `sysdef check <folder>` | Validates field names, fully qualified names and references. Prints counts per layer and any problems, and exits non-zero if there are problems. |
| `sysdef spine <folder>` | Opens a reader in the browser: the HL as one document, each part opening the FSL unit of the same name in place. Reads the YAML again on every page load. `--port N` picks the port, `--no-open` leaves the browser alone. |

| `sysdef maps <folder>` | Opens pictures of the structure in the browser: which unit owns which, and how the units connect. Takes the same `--port` and `--no-open`. See [Maps](#maps). |

`<folder>` is the folder that holds `hl/` and `fsl/`.

### Tools for an agent to read with

An agent can read every file of a sysdef, but it has to assemble the structure itself. These commands print it, as plain text meant to be read whole.

| Command | What it does |
| --- | --- |
| `sysdef agent skill` | Prints the instructions for reading a sysdef with the commands below, as a `SKILL.md`. Give it to any agent, or save it as a skill. |
| `sysdef agent tree <folder> [name]` | Every unit, one line each: how many parts it has, how many other units it refers to and is referred to by, and the first sentence of its description. `--depth N` stops at a level. |
| `sysdef agent show <folder> <name>` | Everything the sysdef says about one thing, the HL and then the FSL: text, parts, requirements, behaviors, data, settings, what it refers to, what refers to it, and the sentence behind each connection. |
| `sysdef agent find <folder> <text>` | Every name and sentence holding the text, in both layers. |
| `sysdef agent rules <folder> [name]` | Every requirement in full, of the system or of one unit. `--must-not` shows only what must never happen. |
| `sysdef agent links <folder> [name]` | The connections between the top-level units, or between the parts of one unit and out of it, strongest first. With two names, every sentence that connects them. |
| `sysdef agent flow <folder> <name>` | One behavior, step by step, opening each behavior its steps name. Marks where a step names a unit but not a behavior, which is where the sysdef stops saying what happens. |

`tree` and `links` show one layer, the HL unless `--layer fsl` is given. A name can be shortened to its tail (`Access` for `OpenClaw.Gateway.Access`) when it is not ambiguous.

### Tools that use a coding agent

Some of what a reader wants is not written in the YAML: which FSL steps keep an HL requirement, for example. A coding agent reads that out of the text and writes it to a file, and the tool checks every claim against the sysdef before showing it. These steps are optional; the tools work without them.

| Command | What it does |
| --- | --- |
| `sysdef spine skill` | Prints the instructions and file format for the requirement links, as a `SKILL.md`. Give it to any agent, or save it as a skill. |
| `sysdef spine links <folder>` | Runs Claude Code (`--agent claude`, the default) or Codex (`--agent codex`) with those instructions, then checks the result. `--model NAME` picks the agent's model. |
| `sysdef spine links check <folder>` | Checks the links file: every cited entity and step must exist and every quote must be in its text word for word. Lists failing links and HL requirements with no item, and exits non-zero if any link fails. |

The links file is `<folder>/.sysdef/spine/links.json`. The reader runs the same check on every page load and shows only the links that pass, so a link goes away by itself when the text it quotes changes.

```
sysdef check examples/openclaw
sysdef spine examples/openclaw
```

## Maps

`sysdef maps <folder>` serves a set of pages that each draw the same two things: the ownership tree, and the connections between units (a `connects_to` entry, or a `[Name]` reference in prose).

Every map shows one layer at a time, chosen with a switch in its top bar: the intent the human wrote (HL) or the implementation the agent wrote (FSL). The two are never blended, because they say different things. Where the FSL names something only the HL defines, such as an external system, that thing still appears so the connection has somewhere to end.

Two views are plain and are the place to start:

| View | What it shows |
| --- | --- |
| Neighbourhood | One unit in the center, its owners above, its parts below, what uses it on the left and what it uses on the right, each with the sentence that makes the connection. Click anything to stand there. The picture has the same shape however large the system is. |
| Ownership tree | Only the tree, until you point at a unit: then everything fades except that unit, the units it is connected to, and one line to each. |

The other views are experiments, kept so you can find out which of them suit your system: nested boxes with bundled wires, a bundle wheel, a transit map, posters at three zoom levels, a wiring schematic, a layer cake, a collapsible matrix, an outline with arcs, an exploded view, a floor plan, flow ribbons, atlas plates, a zoom map, columns with wires, open-in-place boxes, a route finder, a magnifying lens, an impact ripple, a dive, a self-building map, morphing layouts and a physics layout. Some get noisy on a large system and some have little to show on a small one.

Everything on a map comes straight from the YAML. Clicking a connection lists the sentences behind it, and clicking a name opens that unit's text. The pages need no network: the two libraries they use (d3, ISC license, and elkjs, EPL-2.0) are built into the binary, with their licenses in `internal/maps/web/vendor`.

## Version

The language and the `sysdef` binary share one version, set in the `VERSION` file. `sysdef version` prints it, and a test fails if SPEC.md or this README states a different one.

## Tests

| Command | What it covers |
| --- | --- |
| `go test ./...` | The checker (one case per rule), the model, the links check, the reader's and the maps' servers, and the built binary run as a user would run it. Agents are replaced by stand-in scripts, so nothing is spent. Takes about two seconds. |
| `cd e2e && go test` | In headless Chrome: the reader page (folding, the sidebar switches, scroll position, links and their highlighted quotes), and every map on three sysdefs in both layers, plus the neighbourhood view and the ownership tree in detail. Needs Chrome installed. |

There is no CI on pull requests: run both by hand before merging (see AGENTS.md). Neither runs a real coding agent; to try one, run `sysdef spine links` on a copy of an example.

`testdata/kiosk` is a small sysdef written for the tests that uses every construct of the language once.

## About the OpenClaw example

The model in `examples/openclaw` is an independent exercise for testing this language. It is a partial, simplified description informed by OpenClaw's public documentation, and several details are invented. It is not affiliated with or endorsed by the OpenClaw project, and it is not an accurate reference for how OpenClaw works.

## License

MIT. See [LICENSE](LICENSE).
