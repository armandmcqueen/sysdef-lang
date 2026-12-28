// Shared structure helpers for the "map" prototypes (m01..m24). One global: SG.
// Load after common.js. Everything here is computed mechanically from model.json:
// the ownership tree of units, and the connections between them.
//
// The one idea every map page needs: a connection between two deep units can be
// shown at any level, by replacing each end with its nearest ancestor that is on
// screen. SG.cut() does that, so no page ever has to draw all 491 unit pairs.
(function () {
  const SG = (window.SG = {});

  // ---- One layer at a time ----
  // A sysdef has two layers that say different things: the HL is the human's intent, the
  // FSL is the agent's implementation. A map shows one of them, never a blend. The choice
  // is `?layer=hl|fsl` (remembered between pages); a page that can only work on one layer
  // sets window.SG_FORCE_LAYER before loading this file.
  const LAYERS = { hl: "Intent · HL", fsl: "Implementation · FSL" };
  const forced = window.SG_FORCE_LAYER;
  const asked = new URLSearchParams(location.search).get("layer");
  let remembered = null; try { remembered = localStorage.getItem("sysdef-layer"); } catch (e) {}
  SG.layer = forced || (LAYERS[asked] ? asked : LAYERS[remembered] ? remembered : "hl");
  SG.layerName = LAYERS[SG.layer];
  if (!forced) { try { localStorage.setItem("sysdef-layer", SG.layer); } catch (e) {} }
  // Keep the layer in the address whatever a page does with its own query, so a link shows the same view.
  const withLayer = (url) => { const u = new URL(url == null ? location.href : url, location.href); if (!forced) u.searchParams.set("layer", SG.layer); return u.pathname + u.search + u.hash; };
  for (const fn of ["replaceState", "pushState"]) { const orig = history[fn].bind(history); history[fn] = (st, t, url) => orig(st, t, withLayer(url)); }
  history.replaceState(history.state, "", location.href);
  SG.layerSwitch = () => {
    const el = document.createElement("span"); el.className = "sg-layer";
    el.innerHTML = Object.entries(LAYERS).map(([k, v]) => `<button data-layer="${k}" class="${k === SG.layer ? "on" : ""}" ${forced && k !== SG.layer ? "disabled" : ""} title="${forced ? "This view only works on the " + SG.layer.toUpperCase() : k === "hl" ? "What the human asked for" : "What the agent decided to build"}">${v}</button>`).join("");
    el.addEventListener("click", (e) => { const b = e.target.closest("button[data-layer]"); if (!b || b.disabled || b.dataset.layer === SG.layer) return; try { localStorage.setItem("sysdef-layer", b.dataset.layer); } catch (err) {} const u = new URL(location.href); u.search = ""; u.searchParams.set("layer", b.dataset.layer); location.href = u.href; });
    return el;
  };
  // Every page calls SD.header once; the switch goes in that bar.
  const header0 = SD.header;
  SD.header = (...a) => { const r = header0(...a); const bar = document.querySelector(".sd-top"); if (bar && !bar.querySelector(".sg-layer")) { const t = bar.querySelector(".title"); (t ? t.after(SG.layerSwitch()) : bar.appendChild(SG.layerSwitch())); } return r; };

  // Cut the loaded model down to one layer, in place, so that everything built on it
  // (this file, common.js, each page) sees only that layer. An entity stays if it has a
  // record in the layer. A reference from the layer can name something the layer does not
  // define (the FSL names external systems that only the HL describes): that entity, and
  // its owners, are kept too and marked `borrowed`.
  function applyLayer(L) {
    const m = SD.model; if (m.layer) return; m.layer = L;
    const all = m.entities, keep = {};
    for (const f in all) { const r = all[f].layers[L]; if (r) keep[f] = { ...all[f], kind: r.kind, layers: { [L]: r } }; }
    const borrow = (f) => { for (; f && all[f]; f = all[f].owner) if (!keep[f]) keep[f] = { ...all[f], borrowed: true }; };
    for (const k of Object.keys(m)) if (Array.isArray(m[k]) && m[k].length && "layer" in m[k][0]) m[k] = m[k].filter((x) => x.layer === L);
    for (const r of m.refs) borrow(r.target);
    borrow(SD.root);
    m.entities = SD.E = keep;
    SD.out = {}; SD.back = {};
    for (const r of m.refs) { (SD.out[r.src] ||= []).push(r); (SD.back[r.target] ||= []).push(r); }
  }
  SG.isBorrowed = (f) => !!SD.E[f]?.borrowed;

  SG.load = async function () {
    if (SG.nodes) return SG;
    await SD.load();
    applyLayer(SG.layer);
    const E = SD.E;
    // Nodes are units and actors. Everything else (requirements, behaviors, data,
    // settings) belongs to the nearest unit above it.
    const isNode = (f) => E[f] && (E[f].kind === "unit" || E[f].kind === "actor");
    SG.nodeOf = (f) => { while (f && !isNode(f)) f = E[f] ? E[f].owner : f.includes(".") ? f.slice(0, f.lastIndexOf(".")) : null; return f || null; };  // a name this layer does not have belongs to its nearest owner that is here
    SG.nodes = Object.keys(E).filter(isNode);
    SG.units = SG.nodes.filter((f) => E[f].kind === "unit");
    SG.actors = SG.nodes.filter((f) => E[f].kind === "actor");
    SG.root = SD.root;

    // Ownership tree. Children keep the order the YAML lists them in; actors come last.
    const kids = {}; const parent = {};
    for (const u of SG.units) kids[u] = SD.children(u).filter((c) => isNode(c) && E[c].kind === "unit");
    for (const n of SG.nodes) { const o = E[n].owner && SG.nodeOf(E[n].owner); if (o && !kids[o].includes(n)) kids[o].push(n); }
    SD.children = (f) => (kids[f] || []).filter((c) => E[c].kind === "unit");
    for (const p in kids) for (const c of kids[p]) parent[c] = p;
    for (const n of SG.nodes) kids[n] ||= [];
    SG.kids = (f) => kids[f] || [];
    SG.parent = (f) => parent[f] || null;
    SG.isLeaf = (f) => SG.kids(f).length === 0;
    SG.isActor = (f) => E[f]?.kind === "actor";
    SG.isExternal = (f) => !!SD.rec(f, "hl")?.external || (f !== SG.root && SD.isExternal(f));
    SG.inHL = (f) => !!E[f]?.layers.hl;
    SG.inFSL = (f) => !!E[f]?.layers.fsl;
    SG.ancestors = (f) => { const out = []; for (let p = parent[f]; p; p = parent[p]) out.push(p); return out; }; // nearest first
    SG.path = (f) => [...SG.ancestors(f).reverse(), f];                                                           // root first
    SG.depth = (f) => SG.ancestors(f).length;
    SG.within = (f, anc) => f === anc || SG.ancestors(f).includes(anc);
    SG.descendants = (f) => { const out = []; const go = (n) => { for (const c of SG.kids(n)) { out.push(c); go(c); } }; go(f); return out; };
    SG.lca = (a, b) => { const pa = new Set(SG.path(a)); let n = b; while (n && !pa.has(n)) n = parent[n]; return n; };
    SG.name = (f) => E[f]?.name || f.split(".").pop();
    // Tree order: a depth-first walk, so siblings and cousins sit next to each other.
    SG.order = []; (function walk(n) { SG.order.push(n); for (const c of SG.kids(n)) walk(c); })(SG.root);
    SG.index = Object.fromEntries(SG.order.map((f, i) => [f, i]));

    // How much is written inside a node (its own entries, not its children's): for sizing.
    const own = {};
    for (const f in E) { const n = SG.nodeOf(f); if (!n) continue; const o = (own[n] ||= { entries: 0, words: 0 }); o.entries++; for (const l in E[f].layers) o.words += SD.words(E[f].layers[l].text); }
    SG.own = (f) => own[f] || { entries: 0, words: 0 };
    SG.size = (f) => { let s = { ...SG.own(f) }; for (const d of SG.descendants(f)) { s.entries += SG.own(d).entries; s.words += SG.own(d).words; } return s; };

    // Connections. Every reference whose two ends sit in different nodes is one "ref".
    // A "link" is all refs from one node to another (directed).
    //   declared = written in a unit's connects_to list;  mentioned = a [FQN] in prose.
    SG.refs = [];
    for (const r of SD.model.refs) {
      const a = SG.nodeOf(r.src), b = SG.nodeOf(r.target);
      if (!a || !b || a === b) continue;
      SG.refs.push({ a, b, declared: r.via === "connects_to", ref: r });
    }
    SG.links = group(SG.refs, (x) => x.a, (x) => x.b);
    SG.out = {}; SG.in = {};
    for (const l of SG.links) { (SG.out[l.a] ||= []).push(l); (SG.in[l.b] ||= []).push(l); }
    return SG;
  };

  function group(refs, fa, fb) {
    const m = new Map();
    for (const x of refs) {
      const a = fa(x), b = fb(x); if (!a || !b || a === b) continue;
      const k = a + "\u0000" + b;
      let l = m.get(k); if (!l) m.set(k, (l = { a, b, n: 0, declared: 0, mentioned: 0, refs: [] }));
      l.n++; x.declared ? l.declared++ : l.mentioned++; l.refs.push(x);
    }
    return [...m.values()];
  }

  // The nodes on screen when the units in `open` are opened (the root is always open):
  // each opened node shows its children; an unopened node stands for everything inside it.
  SG.visible = (open) => {
    const out = []; const go = (n) => { for (const c of SG.kids(n)) { if (open.has(c) && SG.kids(c).length) go(c); else out.push(c); } };
    go(SG.root); return out;
  };
  // Nearest node of `shown` (a Set or array) at or above f; null if none.
  SG.rep = (f, shown) => { const s = shown instanceof Set ? shown : new Set(shown); for (let n = f; n; n = SG.parent(n)) if (s.has(n)) return n; return null; };
  // Connections between the nodes in `shown`: every ref is lifted to its nearest shown
  // ancestors, then grouped. Refs whose two ends land in the same shown node are left
  // out (they are inside it). Returns [{a, b, n, declared, mentioned, refs}].
  SG.linksAmong = (shown) => { const s = new Set(shown); const memo = {}; const rep = (f) => (f in memo ? memo[f] : (memo[f] = SG.rep(f, s))); return group(SG.refs, (x) => rep(x.a), (x) => rep(x.b)); };
  // cut(open) is what a page draws. `nodes` are the closed boxes on screen, `containers`
  // the opened ones around them (root left out). A link can end on a container: that is
  // a connection the opened unit states itself, not one of its children. `nested` marks
  // links between a container and something inside it.
  SG.cut = (open) => {
    const nodes = SG.visible(open); const shown = new Set(nodes);
    const containers = []; for (const n of nodes) for (const a of SG.ancestors(n)) if (a !== SG.root && !shown.has(a)) { shown.add(a); containers.push(a); }
    const links = SG.linksAmong(shown); for (const l of links) l.nested = SG.within(l.a, l.b) || SG.within(l.b, l.a);
    return { nodes, containers, links };
  };
  // All refs from anything inside A to anything inside B (one direction).
  SG.between = (A, B) => SG.refs.filter((x) => SG.within(x.a, A) && SG.within(x.b, B));
  // Undirected view of a list of links: [{a, b, n, ab: link|null, ba: link|null}] with a < b in tree order.
  SG.pairs = (links) => {
    const m = new Map();
    for (const l of links) { const fwd = SG.index[l.a] <= SG.index[l.b]; const a = fwd ? l.a : l.b, b = fwd ? l.b : l.a; const k = a + "\u0000" + b; let p = m.get(k); if (!p) m.set(k, (p = { a, b, n: 0, ab: null, ba: null })); p.n += l.n; fwd ? (p.ab = l) : (p.ba = l); }
    return [...m.values()];
  };
  // Dependency depth for a set of shown nodes: 0 = uses nothing else shown. Cycles are
  // broken by ignoring the weaker direction of each two-way pair, then longest path.
  SG.layers = (shown, links) => {
    const use = {}; for (const n of shown) use[n] = new Set();
    const w = {}; for (const l of links) w[l.a + "\u0000" + l.b] = l.n;
    for (const l of links) { const back = w[l.b + "\u0000" + l.a] || 0; if (l.n > back || (l.n === back && SG.index[l.a] < SG.index[l.b])) use[l.a].add(l.b); }
    const d = {}; const state = {};
    const go = (n) => { if (state[n] === 2) return d[n]; if (state[n] === 1) return 0; state[n] = 1; let m = 0; for (const t of use[n]) m = Math.max(m, go(t) + 1); state[n] = 2; return (d[n] = m); };
    for (const n of shown) go(n); return d;
  };

  // One shared way to show what a connection is made of: a slide-over listing every
  // reference behind it, each with the sentence that makes it. SG.showLink(a, b) lists
  // both directions between the two nodes (and everything inside them).
  SG.showLink = (a, b) => {
    let el = document.getElementById("sg-link");
    if (!el) { el = document.createElement("div"); el.id = "sg-link"; el.className = "sg-link"; document.body.appendChild(el); el.addEventListener("click", (e) => { if (e.target.closest(".x")) el.classList.remove("open"); }); }
    const dir = (A, B) => {
      const refs = SG.between(A, B); if (!refs.length) return "";
      return `<h3>${SD.refChip(A, SD.short(A))} → ${SD.refChip(B, SD.short(B))} <span class="n">${refs.length}</span></h3>` + refs.map((x) =>
        `<div class="r"><div class="w">${SD.refChip(x.ref.src, SD.short(x.ref.src))} ${x.declared ? '<span class="kind">declared</span>' : '<span class="kind">mentioned</span>'} → ${SD.refChip(x.ref.target, SD.short(x.ref.target))}</div><div class="prose small">${SD.inline(x.ref.sentence || "")}</div></div>`).join("");
    };
    const body = dir(a, b) + dir(b, a);
    el.innerHTML = `<div class="bar"><span>${SD.label("source")} the sentences behind this connection</span><span class="grow"></span><button class="x">close</button></div><div class="body">${body || '<div class="empty">The sysdef states no connection between these two.</div>'}</div>`;
    el.classList.add("open");
  };
  SG.hideLink = () => document.getElementById("sg-link")?.classList.remove("open");

  // Small text helpers for drawing.
  SG.summary = (f) => SD.firstSentence(SD.describe(f, SG.inHL(f) ? "hl" : "fsl")).replace(/\[([^\]]+)\]/g, (_, x) => x.split(".").pop());
  SG.tint = (f, alpha = 0.12) => { const c = SD.color(f); const n = parseInt(c.slice(1), 16); return `rgba(${n >> 16},${(n >> 8) & 255},${n & 255},${alpha})`; };
})();
