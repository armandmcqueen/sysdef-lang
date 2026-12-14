# sysdef-lang

A work-in-progress language for describing software to coding agents. A person writes down what they want built, at whatever level of detail they care about, and an agent records how it will build it. Programs are trees of small YAML units that are mostly natural language, with just enough structure to name things, reference them and draw them.

This is an early design, currently version 0.3.0. Expect it to change.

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

To cut a release, set `VERSION`, then push the matching tag (`v0.3.0`); the `release` workflow builds every platform with goreleaser and publishes them.

| Command | What it does |
| --- | --- |
| `sysdef check <folder>` | Validates field names, fully qualified names and references. Prints counts per layer and any problems, and exits non-zero if there are problems. |
| `sysdef spine <folder>` | Opens a reader in the browser: the HL as one document, each part opening the FSL unit of the same name in place. Reads the YAML again on every page load. `--port N` picks the port, `--no-open` leaves the browser alone. |

`<folder>` is the folder that holds `hl/` and `fsl/`.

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

## Version

The language and the `sysdef` binary share one version, set in the `VERSION` file. `sysdef version` prints it, and a test fails if SPEC.md or this README states a different one.

## Tests

| Command | What it covers |
| --- | --- |
| `go test ./...` | The checker (one case per rule), the model, the links check, the reader's server, and the built binary run as a user would run it. Agents are replaced by stand-in scripts, so nothing is spent. Takes about two seconds. |
| `cd e2e && go test` | The reader page in headless Chrome: folding, the sidebar switches, scroll position, links and their highlighted quotes. Needs Chrome installed. |

There is no CI on pull requests: run both by hand before merging (see AGENTS.md). Neither runs a real coding agent; to try one, run `sysdef spine links` on a copy of an example.

`testdata/kiosk` is a small sysdef written for the tests that uses every construct of the language once.

## About the OpenClaw example

The model in `examples/openclaw` is an independent exercise for testing this language. It is a partial, simplified description informed by OpenClaw's public documentation, and several details are invented. It is not affiliated with or endorsed by the OpenClaw project, and it is not an accurate reference for how OpenClaw works.

## License

MIT. See [LICENSE](LICENSE).
