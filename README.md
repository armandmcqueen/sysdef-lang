# sysdef-lang

A work-in-progress language for describing software to coding agents. A person writes down what they want built, at whatever level of detail they care about, and an agent records how it will build it. Programs are trees of small YAML units that are mostly natural language, with just enough structure to name things, reference them and draw them.

This is an early design, currently version 0.3. Expect it to change.

## What is here

| Path | Contents |
| --- | --- |
| [SPEC.md](SPEC.md) | The working specification: layers, fields, naming rules, what was left out and why, open questions and a change log |
| [examples/fileserver](examples/fileserver) | A static file server, modeled in version 0.1 of the language |
| [examples/openclaw](examples/openclaw) | A subset of an OpenClaw-style personal assistant gateway, modeled in version 0.3 |
| [tools/check.py](tools/check.py) | A small checker that validates field names, fully qualified names and references |

Each example has two trees. `hl/` is the high-level layer, which holds the human's intent. `fsl/` is the layer the agent writes, which holds implementation decisions.

## The three layers

| Layer | Written by | Holds |
| --- | --- | --- |
| HL | The human | Durable intent |
| FSL | The agent | Implementation decisions, for the human to review |
| IL | The agent | Code, which is disposable |

## Running the checker

It needs Python 3 and PyYAML.

```
pip install pyyaml
python3 tools/check.py examples/openclaw
python3 tools/check.py examples/fileserver
```

It prints the number of files, names and references, some statistics per layer, and any problems it found.

## About the OpenClaw example

The model in `examples/openclaw` is an independent exercise for testing this language. It is a partial, simplified description informed by OpenClaw's public documentation, and several details are invented. It is not affiliated with or endorsed by the OpenClaw project, and it is not an accurate reference for how OpenClaw works.

## License

MIT. See [LICENSE](LICENSE).
