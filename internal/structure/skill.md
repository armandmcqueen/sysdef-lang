---
name: read-a-sysdef
description: Find your way around a sysdef (a folder with hl/ and fsl/ trees of YAML describing a piece of software). Use before reading its files, when you need the structure of the system, what one part does, or how two parts connect.
---

# Reading a sysdef

A sysdef describes software as a tree of units. Each unit has a name, a description, and
optionally requirements (`must`, `must_not`), behaviors, data, settings, parts, and
connections to other units. It is a folder with two trees of YAML files:

- **HL** (`hl/`): the intent. What the person wants. Changes only with the person.
- **FSL** (`fsl/`): the implementation. Decisions an agent made about how to build it.

The same name in both is the same thing at two levels. The two say different things, so the
commands show one at a time, or one after the other. Keep them apart when you report what
you found: "the HL requires X" and "the FSL decided Y" are different claims.

## Start with the structure

```
sysdef agent tree <folder>                 every unit of the HL, one line each
sysdef agent tree <folder> --layer fsl     the same for the FSL
sysdef agent tree <folder> --depth 1       only the top level, for a large system
sysdef agent tree <folder> Gateway         only that unit and what is inside it
```

Each line has the unit's name, how many parts it has, how many other units it refers to
(`-> N`) and how many refer to it (`<- N`), and the first sentence of its description. Units
that many others refer to are the ones to understand first.

## Then look at one thing

```
sysdef agent show <folder> Gateway.Access
```

Prints what each layer says about it: its text, parts, requirements, behaviors, data and
settings, what it refers to, what refers to it, and the sentence behind each connection. It works on
anything with a name: give it a requirement, a behavior or a data entry to get its full text
and everything that refers to it.

A name can be shortened to its tail (`Access`); a unit wins over an entry of the same name. Names in the
output can be used as they are in the next command.

## Find something, or list the rules

```
sysdef agent find <folder> approval                every name and sentence holding the text
sysdef agent rules <folder>                        every requirement, in full
sysdef agent rules <folder> Gateway --must-not     only what must never happen, in one unit
```

`show`, `find`, `rules` and `flow` cover both layers unless `--layer` is given. `tree` and `links` show
the HL unless you pass `--layer fsl`.

## Follow something that happens

```
sysdef agent flow <folder> check             one behavior, step by step
```

Prints a behavior's steps and, under each step that names another behavior, that behavior too.
`=>` leads on. `=|` is a stop: the step names a unit but not which of its behaviors, so the
sysdef does not say what happens there. Pick one of the behaviors it lists if you need to go on,
and say in your answer that the step between is yours. The top line lists the behaviors that
name this one, for following it backwards.

## How parts connect

```
sysdef agent links <folder>                        connections between the top-level units
sysdef agent links <folder> Gateway                between the parts of one unit, and out of it
sysdef agent links <folder> --min 3                only the stronger ones
sysdef agent links <folder> Gateway Host           every sentence that connects two units
```

- **Declared**: the unit lists the connection under `connects_to`. A deliberate statement.
- **Mentioned**: the other unit's name appears in prose. Weaker, and sometimes incidental.

The direction is who refers to whom, which is usually but not always who depends on whom: a
unit can refer to one that calls it. The sentence says which. A connection is only what the text says. The absence of one means the sysdef does not state
it, not that the software has none. Read the sentence before relying on a connection.

## When to read the files

`sysdef agent show` prints the file and line of everything it shows. Open the YAML when you need the
exact wording of a description in context, or to change something. For finding your way, the
commands are shorter than the files and already joined up across them.

## Changing a sysdef

Edit the YAML, then run `sysdef check <folder>`. It reports unknown fields, names that do not
match their path, and references to things that do not exist. Do not change the HL unless the
person asked for that change.
