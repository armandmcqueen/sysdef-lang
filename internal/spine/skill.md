---
name: sysdef-spine-links
description: Write the requirement links file that the `sysdef spine` reader shows under each HL requirement. Use when asked to generate or refresh spine links for a sysdef.
---

# Requirement links for `sysdef spine`

A sysdef is a folder holding `hl/` (the human's intent) and `fsl/` (the agent's
implementation decisions), each a tree of YAML units. The `sysdef spine` reader shows
the HL as one document. Under each HL requirement it can show where the FSL keeps that
promise. Those links are not in the YAML, so you read them out of the text and write
them to one file. The reader only shows a link whose quote it can find, word for word,
in the entity the link cites.

## What to produce

One JSON file at `<sysdef folder>/.sysdef/spine/links.json`:

```json
{
  "version": 1,
  "generated_by": "<your agent and model name>",
  "items": [
    {
      "req": "System.Part.requirement-name",
      "refined_by": [
        { "fqn": "System.Part.Sub.stricter-requirement", "quote": "verbatim text from that FSL requirement" }
      ],
      "met_by": [
        { "fqn": "System.Part.Sub.some-behavior", "step": "3", "quote": "verbatim text from step 3" },
        { "fqn": "System.Part.Sub.some-data", "quote": "verbatim text from that entry" }
      ]
    }
  ]
}
```

One item for each requirement in the HL: every entry under `must:` or `must_not:` in a
file under `hl/`. Names are fully qualified: the unit's name (its `system:` or
`component:` value, plus the keys of any inline `components:` above the entry), then a
dot, then the entry's key.

- `refined_by`: FSL requirements (`must` or `must_not` entries under `fsl/`) that state
  the same promise more precisely. At most 4. Not the FSL entry with the same name as
  the requirement; the reader already shows that one. Not a requirement that is only
  related.
- `met_by`: the places in the FSL whose text shows how the promise is kept: a behavior
  step, a data entry, a config entry or a unit's description. At most 6. Prefer the
  passage that enforces or carries out the promise over one that is only on the same
  topic. For a numbered step of a behavior give `step` as written in the text: `"3"`,
  or `"3a"` for a lettered sub-step.
- `quote`: copied word for word from the entity named by `fqn` (from the cited step,
  when there is a `step`). Quote a whole clause or sentence that makes sense on its own,
  roughly 8 to 40 words. Line breaks and runs of spaces do not matter. You may join two
  parts of the same text with `...`. Never paraphrase and never repair the text.

If the sysdef does not show how a requirement is kept, give it empty lists. Do not
stretch: a missing link is correct, a wrong one is not.

## How to work

1. Read every file under `hl/`, then every file under `fsl/`. On a large sysdef work
   one top-level component at a time and add its items to the file as you go.
2. Write the file.
3. Run `sysdef spine links check <sysdef folder>`. It names every link whose entity,
   step or quote it cannot find, and every HL requirement that has no item yet.
4. Fix or remove each failing link and run the check again. Stop when it reports no
   failing links and no requirement without an item.

Do not edit anything under `hl/` or `fsl/`.
