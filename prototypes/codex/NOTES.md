# Codex in sysdef v0.3 — notes

The model of github.com/openai/codex is pinned to commit `cc02805` (2026-12-12), against sysdef-lang v0.3.

| Layer | Files | Lines | Words | Read time |
| --- | --- | --- | --- | --- |
| `hl/` | 17 | ~830 | ~4,100 | 20 min |
| `fsl/` | 59 | ~7,600 | ~47,000 | 3–4 h |

Validate with sysdef-lang's checker:

```
python3 tools/check.py <path>/codex-sysdef
```

It currently reports `problems: none`.

## How to read it

1. `hl/Codex.yaml` has the purpose, the actors and the system-wide requirements. It also has one behavior, `request-to-result`, which traces the main path through the system.
2. The 16 files under `hl/Codex/` each cover one subsystem in 20–120 lines. Children are inline one-paragraph sketches.
3. `fsl/Codex/` has the same names in more depth. Start with `Core.yaml`, `Core/Turn.yaml`, `Tools/Router.yaml` and `Safety/Approvals.yaml`, which hold the heart of the system.

## Abstraction choices

### HL: a concept map, written as if it were intent

The spec defines the HL as the human's durable intent. For an existing codebase nobody has written that down, so the HL records what a person would most plausibly *care about*:

- what each subsystem is for
- the invariants that make Codex trustworthy (sandboxed by default, administrator policy is a floor, the model cannot grant itself authority, every turn ends exactly once, rollout files are the source of truth)
- the major connections

It deliberately has almost no `data`, `config` or `behavior`. The exceptions are three concepts every reader needs (`thread`, `turn`, `item`) and one end-to-end path. Every requirement in the HL is phrased so a non-implementer could say whether they agree with it.

Top-level components are subsystems (16 internal, 6 external). Their children are named and described inline, but not specified. That gave about 60 units in total, which turned out to be the comfortable limit for a concept map.

### FSL: a specification an engineer could rebuild from, with the code as reference

The FSL records:

- mechanisms, states, ordering rules and the reasons behind them
- real defaults, limits and timeouts
- wire and method names, file layouts and config keys

It does not record struct inventories, every flag, rendering, or test scaffolding. Each subsystem had a line budget, roughly in proportion to how much of the system's behavior it carries. Most writers came in 12–27% over budget, and all of the overrun went on facts rather than prose.

### Partition

The partition is by function, not by crate. The 150 crates map onto 16 subsystems. Some ownership calls were forced and are debatable:

- **Code-mode host:** `codex-plugin-host` is under `Tools.CodeMode`, not `Extensibility.Plugins`. Despite its name, it is the V8 host process.
- **Extensions:** the in-repo `ext/*` crates are mechanism (`Core.ExtensionHost`) plus features owned elsewhere (Guardian, Skills, Mcp, …).
- **Process hardening:** it sits under `Safety.Sandbox` for lack of a better home.
- **Cloud config bundle:** it sits under `Config`, although `Requirements` also consumes it.

## Facts worth knowing that the writing surfaced

These either contradict older docs or surprised us:

- **One agent behind every surface.** The TUI and `codex exec` contain no agent logic. They are clients of an in-process app-server, exactly like the IDE and desktop apps.
- **Shell tools.** The legacy `shell` / `local_shell` tools are gone. The only shell tools are `exec_command` and `write_stdin`, over long-lived PTY or pipe processes.
- **No known-safe command list.** A command that matches no exec-policy rule is allowed unless it is classified as dangerous, because the sandbox contains it.
- **No live rollback.** Rewinding is a fork. Ordinary user input is no longer an `Op`. `codex-rs/docs/protocol_v1.md` is stale on both points.
- **MCP client only.** Codex no longer serves MCP; `codex mcp` only manages client config.
- **Claude Code compatibility.** Hooks and plugin layouts are deliberately compatible with Claude Code: same event names, exit-code-2 semantics, and `.claude-plugin` directories are accepted.
- **Python SDK approval default.** The Python SDK's default approval handler auto-accepts if a request reaches it. The default `auto_review` mode usually prevents that.

## Language findings

The ten FSL writers each reported where v0.3 helped or got in the way. These are deduplicated and ranked by how many of the ten subsystems hit them.

### Hit by nearly every subsystem

1. **Brackets in prose (10/10).** Every `[x]` in prose is a reference. That collides with:
   - TOML table names (`[mcp_servers.x]`, `[[environments]]`, `[features]`)
   - Rust attributes (`#[non_exhaustive]`)
   - CLI usage strings (`[PROMPT]`)
   - labels such as `[experimental]`

   Inside a YAML flow mapping it also breaks YAML parsing outright. **Proposal:** contents of backtick code spans are never references.

2. **Named steps (7/10).** Behaviors constantly point at one step of another behavior: "step 8 of `Router.dispatch` goes through `Orchestrator.run`", or "the pre-turn compaction point". This is the spec's open question 1. The evidence it asked for is now here.

3. **Field and enum-member references (6/10).** Requirements want to point at `thread.status`, `approval-policy.never`, `initialize-params.capabilities.experimentalApi` or one state of a lifecycle. Today only the whole entry can be referenced.

4. **Operations and protocols (5/10).** The "interface operations as structure" item from the spec's "Deliberately left out" list is back. The app-server protocol has about 290 methods, about 80 notifications and 8 server requests. Exec-server, hooks, and the internal `Op`/`EventMsg` enums have the same shape. All of them ended up as prose lists in `data`. **Proposal:** an `operations` field (name, direction, params, result).

### Config-heavy codebases strain `config`

5. **Real config keys (5/10).** Names must be lowercase-hyphen, but keys are dotted TOML or camelCase (`code_mode.heartbeat_interval_s`, `updater.autoUpdateEnabled`). The real key ended up in prose, or abused as `type`. **Proposal:** a `key:` (or `source:`) entry field.

6. **Who may set a value, and where (4/10).** "User, project or admin?" and "config file, CLI flag or environment variable?" were the central facts of the Config, Safety and Exec subsystems. Neither has a home.

7. **Precedence and decision tables (4/10).** The config layer order, the MCP approval-mode cascade, the retry classes, and approval policy × permission profile × rule verdict are all tables. They had to be written as numbered prose, which is hard to check for gaps.

8. **Config ↔ requirement and config ↔ behavior links (3/10).** A config value is constrained by an admin requirement owned by another unit, and selects behaviors by matching name. This is the spec's existing open question, now hit three times.

9. **Compact one-line facts.** `key: type = default — note` would halve the size of contract-heavy units. The full `description`/`type`/`default` mapping is heavier than the fact itself.

### Structure and relations

10. **Variants and versions.** Multi-agent V1/V2/V3, realtime V1/V2/V3 and Guardian v2/v3 coexist. The same goes for feature-gated or experimental mechanisms. There is no way to tag them, so a view can't filter to one version or hide experimental parts.

11. **Relations beyond ownership.** Writers wanted several kinds of link that ownership and `connects_to` don't cover:
    - **"Implements":** `ToolRuntime` implemented by Shell and ApplyPatch.
    - **"Installs" or "lists":** ExtensionHost's ordered extension list.
    - **"Contributes to":** one plugin load pass feeding four sibling units.
    - **Reverse or bidirectional links:** "Persistence is called by ThreadManager" can't be recorded from the storage side.

    The spec withdrew `implements` in v0.3. Two subsystems wanted it back.

12. **Requirement coverage.** Requirements stated on a parent, such as Safety's, are met in its children. "How a requirement is met" lives in the child, so nothing shows coverage from the requirement's side. This is the spec's left-out "link from a requirement to what satisfies it".

13. **The shared namespace is case-insensitive in practice.** `tool-policy` the data and `tool-policy` the behavior collided. So did `environment` and `Environments`, and `history-mode` and `History`. This supports the typed-path fallback.

14. **Data defined here but persisted there.** Core defines and writes compaction checkpoints, which Persistence stores. "Owned by the authority" didn't settle which unit owns them (spec open question 2).

### Smaller

15. **Tagged unions.** `type` plus `fields` can't say which fields go with which tag, for example JSONL event variants.

16. **Literal formats.** Things like the patch grammar or exec output layout want an `example` or literal field, separate from the explanation.

17. **Computed defaults.** Values such as "min(catalog, 90% of window)" can only be prose.

18. **The word "requirements."** Codex's admin "requirements" (runtime policy) and sysdef's `must` (spec requirements) clash. This one is a naming wrinkle, not a language problem.

### What worked well

- **Free-text `type`:** it handled lifecycles cleanly (`Ready | Starting | Failed`).
- **Inline vs own-file children:** they let the HL stay compact.
- **The general-purpose `connects_to`:** a single link kind was enough for almost every connection.
- **One schema for both layers:** the HL and FSL share one schema and one set of names. That made it possible to write the HL last, from the FSL writers' summaries, without any renaming.
