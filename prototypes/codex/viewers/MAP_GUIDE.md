# Map prototypes (m01 to m24): build guide

Read `BUILD_GUIDE.md` first. Its hard rules all apply here (only the sysdef is input, no
hand-written content, do not edit shared files, rough is fine but broken is not). This file
adds what is specific to the map series.

## What these are for

Twenty-four different pictures of the same two things in the Codex sysdef:

- the **ownership tree**: which unit owns which (139 units, 3 levels deep under the root,
  22 at the top level of which 6 are external systems, plus 3 actors);
- the **connections** between units (640 references that cross a unit boundary, which make
  492 directed unit-to-unit links).

The reader wants to **quickly understand the structure of the system and how it fits
together**. They build agent harnesses; they do not know Codex's internals. An earlier
attempt (`p02-atlas.html`) was judged poorly implemented. Do not copy it. The likely reasons
it failed are the things to get right:

1. **Never draw every connection at once.** Show connections at the level the reader is
   looking at: a link between two deep units is drawn between their nearest ancestors that
   are on screen. `SG.cut()` / `SG.linksAmong()` do this. At the top level that is 25 boxes
   and 96 connected pairs, which is still a lot: use thickness, bundling, ordering, layout
   or "only on hover/selection" so the picture is readable, not a hairball.
2. **Labels must be readable.** No overlapping text, nothing below 10px, nothing cut off
   without a tooltip. If a label does not fit, the layout is wrong.
3. **The layout must mean something** and be stable. Position, size, order and color each
   encode one stated thing. Say what in a short legend. Use `SD.color(fqn)` for subsystem
   color everywhere.
4. **A line is a claim; make it checkable.** Clicking a connection calls
   `SG.showLink(a, b)`, which lists the sentences behind it. Clicking a unit's name opens
   the source panel (`SD.panel.open(fqn)`, or just render names with `SD.refChip` and call
   `SD.wire()`).
5. **The first screen must already show structure.** No empty canvas waiting for a click.
   Fit the picture to a 1440×900 window (below the 43px top bar) unless the idea is a
   scrolling one.

Honesty labels: the tree is *source*, grouped and counted connections are *computed*. Say
"declared" for a `connects_to` entry and "mentioned" for a `[Name]` reference in prose; the
two are different strengths of evidence and a good picture can show the difference (solid
vs dashed, for example).

## Files

You own exactly one page: `mNN-<name>.html` (name given in your task). Inline `<style>` and
`<script>`. Load, in this order: `common.css`, `graph.css`, then at the end of body
`common.js`, `graph.js`. d3 v7 from a CDN is allowed (`https://cdn.jsdelivr.net/npm/d3@7`),
and so is elkjs (`https://cdn.jsdelivr.net/npm/elkjs@0.9.3/lib/elk.bundled.js`) when you
need real orthogonal or layered graph layout. Prefer SVG. Call
`SD.header("M<NN> · <Title>", "<one-sentence thesis>", ["source","computed"])` and
`SD.wire()`.

Do not edit `graph.js`, `graph.css`, `shot.mjs` or anything else shared. Other agents are
building the other 23 pages in this folder right now; touch only your file.

## One layer at a time

A sysdef has two layers that say different things: the HL is the human's intent, the FSL is
the agent's implementation. **A map shows one of them, never a blend.** `graph.js` does this
for every page: it reads `?layer=hl|fsl` (default `hl`, remembered between pages), cuts the
loaded model down to that layer in place (`SD.E`, `SD.model.refs` and everything in `SG`), adds
the switch to the top bar, and keeps `layer` in the address whatever the page does with its
own query. `SG.layer` is `"hl"` or `"fsl"`, `SG.layerName` its label.

- A layer can name something it does not define (the FSL names external systems that only the
  HL describes). Those entities, and their owners, are kept and flagged: `SG.isBorrowed(f)`.
  The root `Codex` is borrowed in the FSL.
- Measured: HL 62 nodes and 71 references (64 links, mostly 1 or 2 references each, 2 levels
  deep). FSL 142 nodes and 569 references. Nothing may be hard-coded to one of these: default
  thresholds, default selections and layout rules must come from the data, and the first
  screen must be a real picture in both layers.
- A page that can only work on one layer sets `window.SG_FORCE_LAYER = "fsl"` (or `"hl"`) in a
  script before `graph.js`; the switch is then shown disabled. Only m19 does (its traces are
  read from FSL behaviors).

## graph.js (global `SG`), after `await SG.load()`

```
SG.root                      "Codex"
SG.nodes / SG.units / SG.actors     FQN lists. A node is a unit or an actor.
SG.order, SG.index[f]        depth-first tree order and position in it
SG.kids(f)  SG.parent(f)  SG.ancestors(f) (nearest first)  SG.path(f) (root first)
SG.depth(f)  SG.descendants(f)  SG.within(f, anc)  SG.lca(a, b)  SG.isLeaf(f)
SG.isActor(f)  SG.isExternal(f)  SG.inHL(f)  SG.inFSL(f)
SG.name(f)                   short display name ("Turn")
SG.summary(f)                first sentence of its description, references flattened
SG.own(f) / SG.size(f)       {entries, words} written in the node itself / in its whole subtree
SG.nodeOf(fqn)               the node any entity (requirement, behavior, ...) belongs to

SG.refs      [{a, b, declared, ref}]   one per reference crossing a node boundary; `ref` is
             the model.json ref ({src, target, via, sentence, layer, step?})
SG.links     [{a, b, n, declared, mentioned, refs}]   refs grouped by exact (a, b), directed
SG.out[f] / SG.in[f]         links leaving / entering exactly f

SG.cut(open: Set<fqn>)  ->  {nodes, containers, links}
     What to draw when the units in `open` are opened. `nodes` are the closed boxes,
     `containers` the opened ones around them. `links` are grouped between all of those;
     a link ending on a container is something that unit states itself. `l.nested` marks a
     link between a container and something inside it (usually skip or draw differently).
SG.visible(open)             just the node list
SG.linksAmong(shown)         group every ref by its nearest ancestor in `shown`
SG.rep(f, shown)             nearest node of `shown` at or above f
SG.between(A, B)             every ref from inside A to inside B
SG.pairs(links)              undirected: [{a, b, n, ab, ba}] with a before b in tree order
SG.layers(shown, links)      {fqn: depth}; 0 uses nothing else shown (cycles broken by weight)
SG.showLink(a, b)            slide-over with the sentences behind a connection (both ways)
SG.tint(f, alpha)            the subsystem color as a translucent rgba()
```

Measured: `SG.cut(new Set())` gives 25 nodes, 131 directed links, 96 pairs. Opening
`Codex.Core` gives 34 nodes. Opening everything gives 115 leaves, 27 containers, 484 links.
The busiest node (AppServer) has 43 links; most have under 10. Subsystem sizes are very
uneven (Tools has 14 children, Exec has none), so size-encoding layouts need a floor.

LLM-read data already exists in `derived/` (see BUILD_GUIDE). Only m19 and m22 may use it.
Do not run `derive.py`.

## Verifying (required): `shot.mjs`

Do NOT use the chrome-devtools tools; 24 agents share one browser. Use the script, which
starts its own headless browser:

```
node shot.mjs m07-matrix.html /private/tmp/claude-501/s/912440969668/scratchpad/m07-a.png
node shot.mjs "m07-matrix.html?open=Codex.Core" <out.png> --do "document.querySelector('...').click()" --eval "document.querySelectorAll('text').length"
```

It prints console errors and failed requests, and takes `--w/--h/--full/--wait ms`,
repeatable `--do "<js>"` (run before the shot, 400ms apart) and `--eval "<js>"`. Then
`Read` the PNG and look at it as the reader would. Take at least: the first screen, and one
shot per main interaction (use `--do` to click, hover via dispatched events, or support a
`?query` that sets the state). Zoom into dense regions with a second shot at a larger
window or a `clip`-like query if text is small. Iterate until: no console errors, no
overlapping or clipped labels, the thesis is visible on the first screen, every interaction
you describe works. Expect to need several rounds; the first render of a layout is rarely
legible. Screenshot file names must start with your `mNN-`.

Keep any state worth linking to in the URL query (`?open=…`, `?focus=…`) so a state can be
shared and screenshotted.

## Report (keep it short)

What the page shows on the first screen and what each interaction does; what you verified
and how; what is thin or does not work; anywhere the data could not support the idea and
what you did instead. Give the paths of your two or three best screenshots.

---

# The 24 ideas

Each entry: the borrowed field, what to build, and the trap to avoid. "Top level" means the
25 nodes of `SG.cut(new Set())`.

## Static: one picture you could print

**m01 `m01-bundled-boxes.html` · Nested boxes with bundled wires** (software visualization).
A treemap or nested-rectangle layout of the whole tree (all 139 units visible as boxes
inside their parents). Connections are curves routed through the tree path between their
ends (hierarchical edge bundling over rectangle centers), so links between two subsystems
merge into one cable. Default: draw only links that cross a top-level boundary, at low
opacity so cables emerge; hovering a box lights up just its links and names the other ends.
Trap: unreadable leaf labels and a grey smear of lines.

**m02 `m02-bundle-wheel.html` · Bundle wheel** (genomics chord diagrams, Holten's edge
bundling). Leaves around a circle in tree order, subsystem arcs outside them with names,
bundled curves across the middle. Hover a leaf or an arc: its links light up colored by
direction (uses vs used by), others fade. Trap: 115 radial labels need a big enough circle
and consistent rotation; make the wheel fill the window.

**m03 `m03-transit-map.html` · Transit map** (metro maps). Top-level units are stations on
an octilinear (0/45/90 degree) grid; each of the busiest sources of connections is a colored
"line" running through the stations it connects; stations served by many lines are drawn as
interchanges. Derive the lines mechanically (state the rule on the page, for example: one
line per subsystem that declares 4 or more connections, visiting its targets). Trap:
inventing lines the data does not support, and tangled crossings; order the stations to
reduce them.

**m04 `m04-three-posters.html` · Three fixed zoom posters** (the C4 model). Three tabs:
(1) context: Codex as one box with the actors and external systems around it and labelled
arrows; (2) the subsystems inside Codex and their connections; (3) one poster per subsystem
(a picker) showing its children, with everything outside collapsed to labelled stubs on the
edge. Each poster shows only connections at its level, and each arrow carries a short label
taken from the declared `connects_to` text. Trap: poster 2 as a hairball; use a layered
layout (elkjs) and consider showing declared connections only, with mentioned ones on demand.

**m05 `m05-schematic.html` · Wiring schematic** (electronics). Top-level units as chips;
each connection is a named pin on the chip edge (pin label = the other unit's name); wires
are orthogonal with rounded corners (elkjs with ports is the right tool). Where two units
are far apart, use a labelled stub instead of a long wire (an "off-page connector"), and say
so in the legend. Clicking a chip opens it to show its children as sub-chips. Trap: pin
labels colliding; size chips by pin count.

**m06 `m06-layer-cake.html` · Layer cake** (operating system diagrams). Top-level units in
horizontal rows by `SG.layers`, so that connections point downward. Draw downward links
quietly and upward links (the ones that break the layering) loudly, and list them. A toggle
re-does the cake inside one subsystem. Trap: `SG.layers` gives nearly one unit per row for
the top level because the graph is cyclic; merge rows or compute a better layering (elkjs
layered, or group strongly connected units into one row) and say which rule you used.

**m07 `m07-matrix.html` · Collapsible matrix** (the design structure matrix). The tree on
both axes, starting folded to the top level. Cell darkness = number of references from row
to column. Click a row header to open that unit on both axes. Offer two orderings: tree
order, and an ordering that pushes cells toward the lower triangle (so cycles stand out
above the diagonal). Click a cell for `SG.showLink`. Trap: tiny cells and rotated headers
nobody can read; `p14-matrix.html` exists, do better than it, do not copy it.

**m08 `m08-outline-arcs.html` · Outline with arcs** (dependency arcs in linguistics). The
tree as an indented outline down the left, one row per unit, with each unit's one-line
summary beside it. Arcs on the right join connected rows; arc height reflects distance.
Collapsed rows carry their children's connections. Hovering a row highlights its arcs and
lists the other ends. Trap: with every row open it is 139 rows and hundreds of arcs; start
at the top level plus one opened subsystem, and keep arcs thin and bundled by color.

**m09 `m09-exploded.html` · Exploded view** (assembly drawings). One unit at a time, picked
from a tree on the left. Its children are pulled apart around the center with leader lines;
between the children, lines labelled with the declared connection text; around the outside,
the other units this one connects to, as labelled stubs. Trap: becoming a generic node-link
diagram; the point is one part taken apart, with what passes between its pieces written on
the lines.

**m10 `m10-floor-plan.html` · Floor plan** (architecture). Top-level units are rooms; room
area follows `SG.size(f).words`; rooms that are strongly connected share a wall, and each
connection between adjacent rooms is a door in that wall (door width by count). Connections
between rooms that are not adjacent are listed in the room, not drawn across. Children are
smaller rooms inside. Trap: the layout problem is hard; a simple approach is a treemap whose
sibling order comes from a connectivity ordering (for example a spectral or greedy
ordering), then measure and show what share of connections ended up as doors.

**m11 `m11-flow-ribbons.html` · Flow ribbons** (Sankey diagrams). Left to right: actors and
client-facing units on the left, external systems on the right, everything else in columns
by distance from the left side (breadth-first over connections). Ribbon width = number of
references. Cycles drawn as thin return arcs or listed. Trap: d3-sankey rejects cycles;
break them explicitly and show which links were set aside.

**m12 `m12-atlas-plates.html` · Atlas plates** (anatomy atlases). One fixed, well-laid-out
base map of the top two levels (compute it once, never move it). A row of plates overlays
one concern at a time on that same map: declared connections; mentioned connections;
requirements (count per unit, must vs must-not); data entries; settings; behaviors; external
contact (which units touch an external system or an actor). Trap: plates that are just
recolored dots; each plate should make one structural fact obvious, with a one-line caption
computed from the counts.

## Interactive: the reader steers

**m13 `m13-zoom-map.html` · Continuous zoom map** (online maps). One pan-and-zoom canvas
(d3-zoom) holding the whole tree as nested regions. What is drawn depends on zoom: far out,
only top-level regions and thick trunk connections; closer, children fade in and trunks
split into the links between them; closer still, summaries appear. Trap: semantic zoom done
as plain geometric zoom (text that just gets bigger); labels should stay a constant screen
size and detail should appear, not scale.

**m14 `m14-neighbourhood.html` · Neighbourhood view** (social network tools). One unit in
the center. Above it: its owner chain. Below: its children. Left: what uses it. Right: what
it uses, each with the sentence that makes the connection. Click anything to re-center, with
a short transition; back/forward work (URL). Start centered on `Codex.Core`. Trap: long
lists on the left and right; group them by subsystem and show counts.

**m15 `m15-columns.html` · Columns with wires** (the Finder column view). One column per
tree level; selecting a unit shows its children in the next column. For the selected unit,
draw curved wires from it to every unit it connects to that is visible in any column, and
list the ones that are not visible as "elsewhere: Tools › Shell (3)" entries that jump there
on click. Trap: wires to things scrolled out of view.

**m16 `m16-open-in-place.html` · Open-in-place boxes** (IDE dependency tools). Starts as
the top-level boxes with grouped connections. Clicking a box opens it in place: it becomes a
container holding its children, and its connections re-split to the right children. Any
number of boxes can be open. Layout must be recomputed without throwing the reader off
(elkjs layered with compound nodes; animate positions). A "declared only" toggle and a
"hide connections below N" slider keep it readable. Trap: the whole layout jumping on every
click.

**m17 `m17-route-finder.html` · Route finder** (route planners). Pick a start and an end
unit (searchable pickers, plus clickable tree). Show the shortest chains of connections
between them (up to 5, shortest first, both "uses" direction and either direction as an
option), each hop with its sentence. A small map shows the route against the top-level
layout. Trap: paths through hub units that are technically shortest but uninformative; show
several and let the reader exclude a unit.

**m18 `m18-lens.html` · Magnifying lens** (fisheye and map lenses). The whole tree on screen
at once as a compact layout (every unit a small mark in its subsystem's region). A lens
follows the cursor: units under it grow to show names and summaries and their connections
are drawn; everything else stays small. Click to pin the lens. Trap: jitter and unreadable
distortion; a stable "enlarge the hovered subsystem, shrink the rest" (cartesian fisheye) is
better than a round bubble.

## Extremely dynamic: it moves

**m19 `m19-trace.html` · Request trace on the map** (distributed tracing, train control
boards). A fixed top-level map. Pick a behavior (those in `derived/sequences.json`, plus the
main route in `derived/continuations.json`); a marker travels from unit to unit along its
messages, with the quoted step shown as each hop happens, and a scrubber, play/pause and
speed. Units visited stay lit. This page uses LLM-read data: show `SD.provenance` and each
hop's quote. `p17-replay.html` is an earlier attempt at this; look at how it reads the data
but build the map-first version. Trap: participants that do not resolve to a unit; show them
as "not a unit in the sysdef" rather than dropping the hop silently.

**m20 `m20-impact-ripple.html` · Impact ripple** (incident blast-radius tools). A stable map
of all units (grouped by subsystem). Click a unit: an animated wave spreads to everything
that depends on it, ring by ring (1 hop, 2 hops, ...), units colored by hop count, with a
side list per ring. A switch flips direction (what it depends on). Trap: after 3 hops nearly
everything is lit, which says nothing; show the per-ring counts, default to stopping at 2
hops, and let the reader step.

**m21 `m21-dive.html` · Dive** (game world maps). The screen is always the inside of one
unit: its children as large rooms with summaries and the connections between them. Every
connection that leaves the unit is an exit on the border, labelled with where it goes and
grouped by destination subsystem. Clicking a child dives in with a zoom animation; clicking
an exit travels to the other side (the destination's parent, with the arriving child
highlighted); a breadcrumb climbs back out. Trap: a jump cut instead of a zoom; the
animation is the point because it keeps the reader oriented.

**m22 `m22-self-building.html` · Self-building map** (scroll-driven news graphics). Left: the
HL text of the system, one section per top-level unit in the order the HL lists them. Right:
a sticky map. As each section scrolls into view, its unit appears on the map with its
connections to the units already introduced; connections to units not yet introduced show as
dangling stubs that resolve later. Trap: a map that re-layouts on every step; compute the
final layout first and only reveal.

**m23 `m23-morph.html` · Morphing layouts** (animated transitions in data visualization).
The same marks (top-level units and their children) animate between four arrangements:
ownership tree, layer cake (by `SG.layers`), matrix (marks become the diagonal, links become
cells), and circle (bundle wheel). Buttons switch; marks keep their identity and color
through each transition. Hover works in every arrangement. Trap: four mediocre views; keep
each simple and make the transitions smooth (d3 transitions, 700ms).

**m24 `m24-physics.html` · Tuggable physics** (force-directed graphs). A d3-force layout:
units attract what they connect to; each top-level subsystem's children are held inside a
drawn hull. Dragging a unit pulls its neighbours; pinning (double-click) fixes it. Controls:
level (top only / two levels), declared only, minimum link weight. Start from a
deterministic seed and pre-run the simulation so the first screen is settled. Trap: the
classic hairball; default to top level with children on demand, strong minimum weight, and
labels that avoid each other.
