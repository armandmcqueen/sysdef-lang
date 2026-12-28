# Prototypes

Experiments in reading and working with a sysdef. Nothing here is part of the `sysdef` binary, and none of it is tested or kept working as the language changes. It is here so that a prototype is already in the repository when it is time to iterate on it.

## codex/

A large real example and everything built on it.

| Path | What it is |
| --- | --- |
| `codex/hl`, `codex/fsl` | A sysdef of OpenAI's open-source Codex coding agent: 139 units. An independent exercise, written from the public repository; not affiliated with or endorsed by OpenAI, and not an accurate reference for how Codex works. `sysdef check prototypes/codex` passes. |
| `codex/viewers` | 18 ways to read that sysdef (`p01` to `p18`) and 25 maps of its structure (`m01` to `m25`). Plain HTML pages over one generated `model.json`. Start with `viewers/README.md`. |

```
cd prototypes/codex/viewers
uv run serve.py --detach     # prints the address; --status and --stop manage it
```

`index.html` lists the 18 readers and `maps.html` the 25 maps. What grew out of them and shipped: "HL as the spine" became `sysdef spine`, the maps became `sysdef maps`, and the lessons about agents reading a sysdef became `sysdef agent`. The copies here are the earlier versions, specific to the Codex sysdef.

Some of the 18 readers show data an LLM read out of the text (`viewers/derived/`). Rebuilding that data calls a model and costs money; the pages work from the files already here.
