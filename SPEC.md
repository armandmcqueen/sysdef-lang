# Spec language: working specification

Last updated 6 December 2026.

## Status

This is version 0.3.2 of a language for describing software to coding agents. The language has no name yet.

The document records what has been decided and is updated whenever a decision changes. Anything undecided is listed under "Deliberately left out" and "Open questions".

| Version | Contents | Tested on |
| --- | --- | --- |
| 0.1 | Units, requirements, components, connections, names and references | A file server and a subset of OpenClaw |
| 0.2 | Adds `data`, `behavior` and `config` | The same subset of OpenClaw |
| 0.3 | Adds `actors` | The same subset of OpenClaw |
| 0.3.1 | No change to the language. The toolchain adds `sysdef maps` | |
| 0.3.2 | No change to the language. The toolchain adds `sysdef agent` | |

## Purpose and layers

The language lets a person specify what they want built, at whatever level of detail they care about, and lets an agent record how it will be built. A program has three layers.

| Layer | Written by | Holds |
| --- | --- | --- |
| HL (high level) | The human, possibly with an agent's help | Durable intent: the decisions the human has made and cares about |
| FSL | The agent | Implementation decisions, for the human to review. It may add components the HL never mentions |
| IL (implementation level) | The agent | Code in a programming language, Rust so far. It is disposable |

The rules that relate the layers:

- **A layer is defined by who cares, not by how abstract the content is.** The HL can hold a low-level detail the human cares about. The FSL can hold a whole component breakdown the human left open.
- **The HL changes only with the human's involvement.**
- **An FSL decision does not move into the HL by being approved.** It moves only when the human chooses to make it durable intent. "Option A is fine, and B would have been too" stays in the FSL.
- **The HL and FSL are separate trees with the same schema and shared names.** The FSL may repeat HL content or not.
- **Neither layer has to be complete.** How deep each goes is decided per project, not by the language.
- **The FSL does not have to be enough to regenerate the code.** An agent changing one part reads the existing code and makes it fit.

## Design principles

1. **The language records information for agents.** The toolchain around it is agent-driven and is designed separately. The language should outlast any particular set of agent guardrails.
2. **Most content is natural language.** This is especially true of the HL.
3. **A keyword must earn its place.** Something becomes a keyword when a tool or view has to find it without reading prose, for one of three reasons: addressing (other parts point at it by name), locality (it defines where information lives) or shape (a visualization needs it). Keywords also prompt the author about what might be added.
4. **Information is local.** Software is fractal, so a program is a hierarchy of small units and each fact lives with the piece it describes.
5. **Any depth is valid.** Absence means "not stated here". In the HL, what is unstated is the agent's to decide.
6. **A program is a data structure.** YAML is the stored form. Diagrams, filtered views and agent-generated summaries are other representations of the same data.
7. **The language is a record, not a process.** Review flags, questions for the human and lists of rejected alternatives belong to the toolchain.
8. **Be specific and add things when the language breaks.** Nothing is added for a problem that has only been predicted.
9. **Learn from SysML what to model, not how.** Its list of concerns is useful. Its precision assumes readers that cannot interpret intent, and there is a programming language underneath this one.

## Units and files

A program is a tree of units. A unit is a YAML mapping, and every unit has the same fields at every level of the tree.

- **The root unit** starts with `system: <name>`.
- **Every other unit** is a component. In its own file it starts with `component: <fully qualified name>`.
- **A child can be stored inline or in its own file.** Inline, it is a mapping under its parent's `components`. An empty entry under `components` means the child has its own file. The tree is the same either way.
- **Files mirror names.** The HL lives under `hl/` and the FSL under `fsl/`. A unit's path is its name with dots replaced by slashes.
- **Prose goes in YAML block scalars** (`>` or `|`), so that `[Name]` references are not read as YAML lists.

```
hl/
  OpenClaw.yaml
  OpenClaw/
    Gateway.yaml
    Gateway/
      Access.yaml
      Queue.yaml
fsl/
  OpenClaw/
    Gateway.yaml
    Gateway/
      Access.yaml
      Queue.yaml
```

The FSL does not have to contain a file for every HL unit.

## Fields

A unit can have these fields. All are optional apart from the header.

| Field | Shape | Meaning |
| --- | --- | --- |
| `system` or `component` | A name | The header of a unit stored in its own file |
| `description` | Prose | What the unit is and does |
| `external` | `true` | The unit is a system that exists but is not built by us |
| `actors` | Map of name to prose, or to a mapping with `description` and `connects_to` | The roles people play when they use this unit (added in 0.3) |
| `must` | Map of name to prose | Named requirements: things that have to be true |
| `must_not` | Map of name to prose | Named requirements: things that must never happen |
| `components` | Map of name to unit, or to nothing | The parts this unit owns |
| `connects_to` | Map of fully qualified name to prose | Links from this unit to any other entity |
| `data` | Map of name to entry | Things this unit is the authority on (added in 0.2) |
| `behavior` | Map of name to prose | Things this unit does that take more than one step (added in 0.2) |
| `config` | Map of name to entry | Settings the owner can change (added in 0.2) |

Three rules give the fields their meaning:

- **Ownership is the only parent-and-child relationship.** A child under `components` is a part of its parent, and every unit has exactly one owner.
- **A requirement applies to everything its unit owns.** A requirement on the system covers the whole tree.
- **`connects_to` is one general link.** Its prose says what kind of link it is, such as "sends requests to", "implements", "reads from" or "publishes events that X subscribes to". It is recorded on the unit that initiates it.

### Actors

People are not components. An actor is a role that a person plays, and the language treats it as its own kind of entity.

- **An actor is a role, not an individual.** In OpenClaw the owner and a sender can be the same person.
- **Actors are people. Outside systems are external components.** A chat service or a model provider is software the system connects to, so it stays under `components` with `external: true`.
- **Actors are named like everything else.** They are capitalized and have fully qualified names, such as `OpenClaw.Owner`.
- **Any unit can declare actors.** Most will sit on the system.
- **A step performed by a person references the actor.** Listing every behavior that references an actor shows what that role can do.

```yaml
actors:
  Owner:
    description: >
      The person who runs the assistant. Approves senders and approves
      risky commands.
    connects_to:
      OpenClaw.Cli: Types commands and reads their output.
  Sender: >
    Anyone who messages the assistant on a chat service. May or may not
    be the owner.
```

## Names and references

Every unit, actor, requirement, data entry, behavior and config entry has a fully qualified name: the path of owners from the root, joined with dots.

```
OpenClaw
OpenClaw.Gateway
OpenClaw.Gateway.Access
OpenClaw.Gateway.Access.approval-is-explicit
OpenClaw.Gateway.Access.pairing-request
```

- **One namespace per unit.** A unit's components, actors, requirements, data, behaviors and config entries cannot share a name, so a path is never ambiguous.
- **Naming convention.** Components and actors are capitalized. Everything else is lowercase with hyphens.
- **The name is the identity across layers.** `OpenClaw.Gateway` in the HL and in the FSL is the same entity described at two levels.
- **Connections have no name of their own.** A connection is identified by its two ends.
- **References are always fully qualified in stored form.** Views may shorten them for display.
- **A reference can point at anything in either layer.** It appears as a key under `connects_to`, or as `[Fully.Qualified.Name]` inside any prose.
- **Moving or renaming a unit changes its name** and every reference to it. An agent or tool does the rewrite.

If the shared namespace causes trouble, the fallback is a typed path such as `FileServer.components.Server.requirement.serve-outside-root`.

## Data and config entries

An entry under `data` or `config` is either a string of prose or a mapping. The mapping can carry a description, a shape, or both.

| Key | Meaning |
| --- | --- |
| `description` | Prose about the thing |
| `type` | What kind of value it is, as free text, such as `string`, `timestamp` or `pending \| approved \| expired` |
| `fields` | Named parts. Each field is itself a string or a mapping of this same shape |
| `default` | For `config` entries, the value used when the owner sets nothing |

- **Partial is normal.** Listing three fields does not claim there are only three.
- **Mixed is allowed.** One field can be a bare type, the next a sentence, the next a nested structure.
- **Types are text, not a type system.** The language does not define what `timestamp` means. The agent reads it, and the programming language underneath gives it a real type.
- **Data is owned by the unit that is the authority on it**, meaning the unit that creates, keeps or defines it. Other units reference it by name. This rule is proposed and not yet confirmed.

```yaml
data:
  allow-store: >
    The senders approved for direct chats on a channel. Kept on disk.

  message:
    description: The common form every channel turns a chat message into.
    fields:
      conversation:
        fields:
          kind: direct | group
          id: string
          thread: Optional. Present for a thread or topic in a group.
      text: string
      mentioned: Whether the assistant was mentioned. Only matters in groups.

config:
  port:
    type: integer
    default: 18789
```

A `behavior` entry is prose only. Steps are written as a numbered list inside it.

## A complete unit

This HL unit uses every field except `actors`. It is adapted from the OpenClaw model.

```yaml
component: OpenClaw.Gateway.Access
description: >
  Decides who may talk to the assistant. Direct chats follow the
  channel's policy. Groups are handled separately: only groups the
  owner has listed are served, and only when the assistant is mentioned.

must:
  approval-is-explicit: >
    A sender becomes approved only through an action by the owner.

must_not:
  dm-approval-opens-groups: >
    Approving a sender for direct chats grants them nothing in groups.

config:
  dm-policy:
    description: Who may start a direct chat. Set per channel.
    type: pairing | allowlist | open | disabled
    default: pairing

data:
  pairing-request:
    description: >
      One unknown sender's request to talk to the assistant. Kept on
      disk, at most 3 pending per channel.
    fields:
      sender: The sender's id on the channel.
      code: 8 characters, upper-case letters and digits.
      expires_at: timestamp
      status: pending | approved | expired
  allow-store: >
    The senders approved for direct chats on a channel. Kept on disk.
    Only [OpenClaw.Gateway.Access.pairing] adds to it.

behavior:
  pairing: |
    Starts when an unknown sender writes under the pairing policy.
    1. If the sender already has a pending
       [OpenClaw.Gateway.Access.pairing-request], do nothing.
    2. Otherwise create one and reply with its code.
    3. The owner approves the code through [OpenClaw.Cli].
    4. The sender is added to [OpenClaw.Gateway.Access.allow-store].

components:
  GroupList:
    description: The groups the owner has listed, per channel.

connects_to:
  OpenClaw.Gateway.Sessions: Passes on each allowed message.
  OpenClaw.Gateway.Channel: Sends the pairing code to an unknown sender.
```

## Conventions

These needs are met by how the existing fields are used, not by a keyword.

| Need | How it is written |
| --- | --- |
| What a connection carries, and how | Prose on the `connects_to` entry, including publish and subscribe |
| An interface with several implementations | A component described as an interface, with each implementation as a child |
| An implementation owned somewhere else | The implementation lists the interface under `connects_to` with "Implements it" |
| A lifecycle | Prose in the data entry, or its states listed as a `type` |
| How many of something exist at runtime | Prose in the data entry, such as "one per session key" |
| A sequence of steps | A numbered list inside a `behavior` entry |
| How a requirement is met | A sentence in the FSL unit that meets it, with a `[reference]` to the requirement |
| Scope and non-goals | Prose in the unit's description |
| Something that exists only for tests | Prose in the unit's description |

## Deliberately left out

Each of these was considered and left out. The last column says what evidence would bring it in.

| Left out | Handled today by | Would come back if |
| --- | --- | --- |
| Named steps inside a behavior | A numbered list in prose | Something has to reference a single step. The OpenClaw model already says "step 5 of" the agent loop |
| Structured states | Prose, or a `type` listing the states | A requirement or view has to address one state |
| A link from a requirement to what satisfies it | A prose reference | A view of requirement coverage is wanted |
| An `implements` field | Nesting, or prose on `connects_to` | A view of what ships has to tell alternatives from parts |
| Typed connections and flows | Prose on `connects_to` | A view has to follow one kind of link without reading prose |
| Counts of instances | Prose | A tool has to reason about how many exist |
| Interface operations as structure | Prose in the description | Protocols become too large for a paragraph |
| Tests and verification | Nothing | It gets its own design discussion |
| Permanent ids separate from names | Names | Renames become painful |
| User-defined types | A fixed set of built-in concepts | The built-in set has proven itself. This is the long-term direction |

Two things were removed for good because they belong to the toolchain: markers that flag a decision for human review, and enforcement modes on requirements.

## Open questions

1. **Should `behavior` get a structured form?** It is prose only today. The structured form would be named steps.
2. **Who owns a piece of data?** The proposal is the unit that is the authority on it. The alternative is the nearest unit that contains everything touching it.
3. **Does the FSL need anything the HL does not have?** Both use the same schema today. An explicit record of a decision was tried and dropped.
4. **How does the IL link back to the FSL?** Nothing yet says which code belongs to which unit.
5. **Where do tests and verification live?**
6. **How should an existing codebase be lifted into an FSL?** This was proposed as the starting point for real projects and has not been designed.
7. **What is the language called?**

Applying version 0.2 to the OpenClaw subset raised four more:

- **Can a field inside a data entry be referenced by name?** A requirement about a run's status can point at the run but not at the status field.
- **When is something a behavior and when is it a component?** Compaction ended up as both.
- **Should names that differ only by case be allowed?** `Agent.compaction` and `Agent.Compaction` both exist. The typed-path fallback would remove the problem.
- **How does a config value select a behavior?** The queue's `mode` has the values steer, followup and interrupt, and there are behaviors with the same three names. Only the matching names connect them.

Applying version 0.3 raised one more:

- **Can a role be assigned at runtime?** OpenClaw's command owner is a role that one sender comes to hold. It is recorded as data today.

## Change log

| Date | Decision |
| --- | --- |
| 6 Dec 2026 | Added `actors`. People are roles, not components. Outside systems stay as external components |
| 6 Dec 2026 | `data` and `config` entries can be prose, a schema, or a mix of both |
| 6 Dec 2026 | Added `data`, `behavior` and `config`, after the OpenClaw model showed that state, sequences and settings had no home |
| 6 Dec 2026 | Detail about a connection stays as prose on `connects_to`. No separate flow construct |
| 6 Dec 2026 | An `implements` field was considered and withdrawn. Nesting and `connects_to` cover it |
| 6 Dec 2026 | References are always fully qualified and can point at anything |
| 6 Dec 2026 | A connection can link any two units and is recorded on the one that initiates it |
| 6 Dec 2026 | Fully qualified names are dotted paths, with one namespace per unit |
| 6 Dec 2026 | YAML is the stored form. No custom syntax |
| 6 Dec 2026 | Keywords cut to the hierarchy, named requirements and connections. Everything else became prose |
| 6 Dec 2026 | Review markers and lists of alternatives removed from the FSL as toolchain concerns |
| 3 Dec 2026 | Components are built into the language. User-defined types are deferred as too generic too soon |
| 3 Dec 2026 | How deep the HL and FSL go is not set by the language |
| 3 Dec 2026 | The FSL does not have to be enough to regenerate the code, because agents read the code and adapt |
| 3 Dec 2026 | The HL and FSL are separate documents. The code is disposable. The language is designed separately from the toolchain |
