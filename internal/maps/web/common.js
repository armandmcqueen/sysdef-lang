// Shared helpers for every map of a sysdef. Plain script, one global: SD.
//
// What lives here is what every page would otherwise reinvent: loading the
// model, turning sysdef prose into HTML (references become chips), rendering an
// entity the same way everywhere (so checking a citation always looks the
// same), the slide-over source panel, and the three honesty labels.
(function () {
  const SD = (window.SD = {});

  // One stable color per top-level unit, so it is recognizable in every view. Colors are
  // handed out in the order the sysdef lists its top-level units; external systems and
  // actors are grey.
  const COLORS = ["#1e63d6", "#c2185b", "#2e7d32", "#ef6c00", "#6a1b9a", "#00838f", "#c62828", "#6d4c41", "#558b2f", "#4527a0", "#0277bd", "#ad1457", "#7b8d00", "#546e7a", "#8d6e63", "#0097a7"];
  const EXTERNAL = "#8a8a8f";
  let palette = {}, externals = new Set();

  const esc = (s) => String(s ?? "").replace(/[&<>"]/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" }[c]));
  SD.esc = esc;

  SD.load = async function () {
    if (SD.model) return SD.model;
    const m = (SD.model = await (await fetch("model.json")).json());
    SD.E = m.entities;
    SD.out = {}; SD.back = {};
    for (const r of m.refs) {
      (SD.out[r.src] ||= []).push(r);
      (SD.back[r.target] ||= []).push(r);
    }
    SD.root = Object.values(SD.E).find((e) => !e.owner).fqn;
    // Every unit record carries every list, so a view never has to ask whether one is there.
    for (const e of Object.values(SD.E)) for (const r of Object.values(e.layers)) {
      if (r.kind === "unit") for (const k of ["components", "actors", "must", "must_not", "data", "behavior", "config"]) r[k] ||= [];
      if (r.kind === "unit" || r.kind === "actor") r.connects_to ||= [];
    }
    let n = 0;
    for (const e of Object.values(SD.E)) {
      if (e.owner !== SD.root || e.kind !== "unit") continue;
      const name = e.fqn.slice(SD.root.length + 1);
      if (Object.values(e.layers).some((r) => r.external)) externals.add(name); else palette[name] = COLORS[n++ % COLORS.length];
    }
    return m;
  };

  SD.e = (fqn) => SD.E[fqn];
  // Preferred layer record for an entity: FSL (the detailed one) unless asked otherwise.
  SD.rec = (fqn, layer) => { const e = SD.E[fqn]; return e && (e.layers[layer || "fsl"] || e.layers.fsl || e.layers.hl); };
  SD.kind = (fqn, layer) => { const r = SD.rec(fqn, layer); return r ? r.kind : "?"; };
  SD.short = (fqn) => fqn === SD.root ? fqn : fqn.slice(SD.root.length + 1);
  SD.unitOf = (fqn) => { let f = fqn; while (f && SD.E[f] && SD.E[f].kind !== "unit") f = SD.E[f].owner; return f; };
  SD.subsystem = (fqn) => fqn.split(".")[1] || null;
  SD.subsystems = () => SD.children(SD.root).map((f) => f.split(".")[1]);
  SD.isExternal = (fqn) => externals.has(SD.subsystem(fqn));
  SD.color = (fqn) => palette[SD.subsystem(fqn)] || EXTERNAL;
  SD.children = (fqn) => {
    const e = SD.E[fqn]; if (!e) return [];
    const seen = new Set(); const out = [];
    for (const l of ["hl", "fsl"]) for (const c of (e.layers[l]?.components || [])) if (!seen.has(c)) { seen.add(c); out.push(c); }
    return out;
  };
  SD.firstSentence = (text) => {
    const flat = String(text || "").replace(/\s+/g, " ").trim();
    const m = flat.match(/^.*?[.!?](?=\s+[A-Z\[`("']|$)/);
    return m ? m[0] : flat;
  };
  SD.describe = (fqn, layer) => {
    const r = SD.rec(fqn, layer); if (!r) return "";
    return r.description ?? r.entry?.description ?? r.intro ?? r.text ?? "";
  };
  SD.words = (t) => (String(t || "").match(/\S+/g) || []).length;

  // ---- prose ---------------------------------------------------------------
  SD.refChip = (fqn, label) => {
    const known = !!SD.E[fqn];
    return `<a class="ref${known ? "" : " missing"}" data-fqn="${esc(fqn)}" style="--sub:${SD.color(fqn)}">${esc(label || SD.short(fqn))}</a>`;
  };
  // Inline markup: escape, then `code` and [References].
  SD.inline = (text) =>
    esc(text)
      .replace(/`([^`\n]+)`/g, (_, c) => `<code>${c}</code>`)
      .replace(/\[([A-Za-z][\w.-]*)\]/g, (m, f) => (SD.E[f] ? SD.refChip(f) : m));
  // Block markup: blank-line paragraphs and "- " bullets, as the YAML block scalars use them.
  SD.prose = (text, cls) => {
    let src = String(text || "").trim();
    // YAML folded scalars (">") arrive with each paragraph on one long line, separated by a
    // single newline; literal ones ("|") are hard-wrapped near 80 columns with blank lines
    // between paragraphs. A long line means folded, so every newline is a paragraph break.
    if (src.split("\n").some((l) => l.length > 110)) src = src.replace(/\n+/g, "\n\n");
    const blocks = src.split(/\n\s*\n/);
    const html = blocks.map((b) => {
      const lines = b.split("\n");
      if (lines.every((l) => /^\s*-\s+/.test(l) || /^\s{2,}\S/.test(l)) && /^\s*-\s+/.test(lines[0])) {
        const items = []; for (const l of lines) { if (/^\s*-\s+/.test(l)) items.push(l.replace(/^\s*-\s+/, "")); else items[items.length - 1] += " " + l.trim(); }
        return `<ul>${items.map((i) => `<li>${SD.inline(i)}</li>`).join("")}</ul>`;
      }
      // a paragraph followed by bullets
      const firstBullet = lines.findIndex((l) => /^\s*-\s+/.test(l));
      if (firstBullet > 0) {
        const items = []; for (const l of lines.slice(firstBullet)) { if (/^\s*-\s+/.test(l)) items.push(l.replace(/^\s*-\s+/, "")); else items[items.length - 1] += " " + l.trim(); }
        return `<p>${SD.inline(lines.slice(0, firstBullet).join(" "))}</p><ul>${items.map((i) => `<li>${SD.inline(i)}</li>`).join("")}</ul>`;
      }
      return `<p>${SD.inline(lines.join(" "))}</p>`;
    }).join("");
    return `<div class="prose ${cls || ""}">${html}</div>`;
  };
  SD.label = (kind, text) => `<span class="lbl ${kind}">${esc(text || { source: "source", computed: "computed", llm: "read by an LLM", hl: "HL", fsl: "FSL" }[kind])}</span>`;

  // ---- entity rendering ----------------------------------------------------
  const stepsHtml = (rec) => {
    if (!rec.steps || !rec.steps.length) return SD.prose(rec.text);
    // A step's text may carry "- " bullet lines (kept on their own lines by the loader).
    const body = (t) => {
      const [head, ...bul] = String(t).split(/\n(?=-\s)/);
      return SD.inline(head) + (bul.length ? `<ul>${bul.map((b) => `<li>${SD.inline(b.replace(/^-\s+/, ""))}</li>`).join("")}</ul>` : "");
    };
    SD.stepBody = body;
    const li = (s) => `<li data-step="${esc(s.n)}">${body(s.text)}${s.sub?.length ? `<ol>${s.sub.map((x) => `<li data-step="${esc(s.n + x.n)}">${body(x.text)}</li>`).join("")}</ol>` : ""}</li>`;
    return `${rec.intro ? SD.prose(rec.intro) : ""}<ol class="steps">${rec.steps.map(li).join("")}</ol>`;
  };
  SD.stepsHtml = stepsHtml;
  const typeChips = (t) => {
    const parts = String(t).split("|").map((x) => x.trim()).filter(Boolean);
    if (parts.length < 2 || String(t).length > 240) return `<div class="default">type: ${SD.inline(String(t))}</div>`;
    return `<div class="types">${parts.map((p) => `<span class="t">${SD.inline(p)}</span>`).join("")}</div>`;
  };
  const fieldsTable = (fields) => `<table class="fields">${Object.entries(fields).map(([fn, f]) =>
    `<tr><td class="fn">${esc(fn)}</td><td class="fd">${entryBody(f)}</td></tr>`).join("")}</table>`;
  const entryBody = (en) => {
    let h = "";
    if (en.description) h += SD.prose(en.description, "small");
    if (en.type !== undefined) h += typeChips(en.type);
    if (en.default !== undefined) h += `<div class="default">default: ${SD.inline(String(en.default))}</div>`;
    if (en.fields) h += fieldsTable(en.fields);
    return h;
  };
  SD.entryBody = entryBody;

  const layerTag = (l) => SD.label(l);
  // One named entry (requirement, behavior, data, config) as a block.
  SD.renderEntry = (fqn, layer, opts = {}) => {
    const e = SD.E[fqn]; const rec = e.layers[layer]; if (!rec) return "";
    const k = rec.kind;
    const head = `<div class="head">${k === "must" || k === "must_not" ? `<span class="tag">${k === "must" ? "must" : "must not"}</span>` : ""}<span class="nm" data-fqn="${esc(fqn)}">${esc(e.name)}</span>${opts.showLayer ? layerTag(layer) : ""}</div>`;
    let body;
    if (k === "behavior") body = stepsHtml(rec);
    else if (k === "data" || k === "config") body = entryBody(rec.entry);
    else body = SD.prose(rec.text);
    return `<div class="item ${k === "must" || k === "must_not" ? "req " + k : ""}" id="${esc("e-" + fqn)}">${head}${body}</div>`;
  };

  const section = (title, n, html) => html ? `<section><h2>${esc(title)}${n != null ? ` <span class="n">${n}</span>` : ""}</h2>${html}</section>` : "";
  const crumbs = (fqn) => {
    const parts = fqn.split("."); let acc = [];
    return parts.slice(0, -1).map((p) => { acc.push(p); return `<a class="nav" data-fqn="${esc(acc.join("."))}">${esc(p)}</a>`; }).join(" . ");
  };
  SD.backlinksHtml = (fqn) => {
    const rows = (SD.back[fqn] || []).filter((r) => r.src !== fqn);
    if (!rows.length) return "";
    const groups = {};
    for (const r of rows) (groups[SD.kind(r.src, r.layer) + (r.via === "connects_to" ? " (declared connection)" : "")] ||= []).push(r);
    const order = Object.keys(groups).sort();
    return order.map((g) => `<div class="back-group"><div class="cap">${esc(g)} · ${groups[g].length}</div>${groups[g].map((r) =>
      `<div class="back-row">${SD.refChip(r.src)}<span class="s">${r.step ? `<span class="kind">step ${esc(r.step)}</span> ` : ""}${SD.inline(r.sentence)}</span></div>`).join("")}</div>`).join("");
  };

  // The full page for one entity. Units get every section; other kinds get
  // themselves, their owner and who references them.
  SD.renderEntity = (fqn, opts = {}) => {
    const e = SD.E[fqn];
    if (!e) return `<div class="ent"><h1>${esc(fqn)}</h1><p class="empty">No entity with this name in the model.</p></div>`;
    const hl = e.layers.hl, fsl = e.layers.fsl, main = fsl || hl;
    const layers = Object.keys(e.layers);
    let h = `<div class="ent"><div class="crumbs">${crumbs(fqn)}</div><h1><span class="dot" style="--sub:${SD.color(fqn)}"></span>${esc(e.name)} <span class="kind">${esc(main.kind.replace("_", " "))}</span>${main.external ? '<span class="kind">external</span>' : ""}</h1>`;
    h += `<div class="meta">${layers.map(layerTag).join(" ")} <span class="file">${esc(main.file)}:${main.line}</span>${hl && fsl ? "" : `<span>only in the ${layers[0].toUpperCase()}</span>`}</div>`;

    if (main.kind !== "unit" && main.kind !== "actor") {
      for (const l of ["hl", "fsl"]) if (e.layers[l]) h += (l === "hl" && fsl ? `<div class="intent"><div class="cap">Intent (HL)</div>${SD.renderEntry(fqn, "hl")}</div>` : SD.renderEntry(fqn, l));
      h += section("Owned by", null, SD.refChip(e.owner));
      h += section("Referenced by", (SD.back[fqn] || []).length, SD.backlinksHtml(fqn));
      return h + "</div>";
    }

    if (hl && fsl && hl.description) h += `<div class="intent"><div class="cap">Intent (HL)</div>${SD.prose(hl.description)}</div>`;
    h += SD.prose(main.description || "");

    const both = (field) => {
      const seen = new Set(); let out = "";
      for (const l of ["hl", "fsl"]) for (const f of (e.layers[l]?.[field] || [])) {
        const key = f + l; if (seen.has(key)) continue; seen.add(key);
        out += field === "actors" ? `<div class="item"><div class="head"><span class="nm" data-fqn="${esc(f)}">${esc(SD.E[f].name)}</span>${layerTag(l)}</div>${SD.prose(SD.E[f].layers[l].description)}${connList(SD.E[f].layers[l].connects_to)}</div>` : SD.renderEntry(f, l, { showLayer: hl && fsl });
      }
      return out;
    };
    const count = (field) => new Set([...(hl?.[field] || []), ...(fsl?.[field] || [])]).size || null;
    const connList = (list) => list && list.length ? `<div class="conn">${list.map((c) => `${SD.refChip(c.target)}<span class="prose small">${SD.inline(c.text)}</span>`).join("")}</div>` : "";

    h += section("Actors", count("actors"), both("actors"));
    const nreq = (count("must") || 0) + (count("must_not") || 0);
    h += section("Requirements", nreq || null, both("must") + both("must_not"));
    h += section("Behaviors", count("behavior"), both("behavior"));
    h += section("Data", count("data"), both("data"));
    h += section("Config", count("config"), both("config"));
    const kids = SD.children(fqn);
    h += section("Parts", kids.length || null, kids.length ? `<div class="children">${kids.map((c) => `<div class="child">${SD.refChip(c, SD.E[c].name)}<span class="s">${SD.inline(SD.firstSentence(SD.describe(c, "hl") || SD.describe(c)))}</span></div>`).join("")}</div>` : "");
    const conns = []; const seenC = new Set();
    for (const l of ["fsl", "hl"]) for (const c of (e.layers[l]?.connects_to || [])) if (!seenC.has(c.target)) { seenC.add(c.target); conns.push(c); }
    h += section("Connects to", conns.length || null, connList(conns));
    h += section("Referenced by", (SD.back[fqn] || []).filter((r) => r.src !== fqn).length || null, SD.backlinksHtml(fqn));
    return h + "</div>";
  };

  // ---- hover card + source panel ------------------------------------------
  let hover;
  const showHover = (a) => {
    const fqn = a.dataset.fqn, e = SD.E[fqn]; if (!e) return;
    hover ||= document.body.appendChild(Object.assign(document.createElement("div"), { className: "sd-hover" }));
    hover.innerHTML = `<div class="fq">${esc(fqn)} · ${esc(SD.kind(fqn).replace("_", " "))}</div><div class="txt">${SD.inline(SD.firstSentence(SD.describe(fqn, "hl") || SD.describe(fqn)) || "(no description)")}</div>`;
    hover.style.display = "block";
    const r = a.getBoundingClientRect(), w = hover.offsetWidth, hh = hover.offsetHeight;
    hover.style.left = Math.max(8, Math.min(window.innerWidth - w - 8, r.left)) + "px";
    hover.style.top = (r.bottom + hh + 12 > window.innerHeight ? r.top - hh - 6 : r.bottom + 6) + "px";
  };
  const hideHover = () => { if (hover) hover.style.display = "none"; };

  SD.panel = {
    el: null, stack: [],
    open(fqn, opts = {}) {
      if (!this.el) {
        this.el = document.body.appendChild(Object.assign(document.createElement("aside"), { className: "sd-panel" }));
        this.el.innerHTML = `<div class="bar"><button data-act="back">←</button><span class="lbl source">source</span><span class="grow">the sysdef's own text</span><button data-act="close">close</button></div><div class="body"></div>`;
        this.el.querySelector('[data-act="close"]').onclick = () => this.close();
        this.el.querySelector('[data-act="back"]').onclick = () => { this.stack.pop(); const p = this.stack.pop(); if (p) this.open(p.fqn, p.opts); else this.close(); };
        document.addEventListener("keydown", (ev) => { if (ev.key === "Escape") this.close(); });
      }
      this.stack.push({ fqn, opts });
      const body = this.el.querySelector(".body");
      // Entries open their owning unit, scrolled to the entry, so context is never lost.
      const unit = SD.unitOf(fqn) || fqn;
      body.innerHTML = SD.renderEntity(unit);
      this.el.classList.add("open");
      body.scrollTop = 0;
      const target = body.querySelector("#" + CSS.escape("e-" + fqn));
      if (target) { target.scrollIntoView({ block: "start" }); target.style.background = "#fffbe6"; }
      // A name can be one kind in the HL and another in the FSL (two blocks share the id):
      // for a step citation use the block that actually has that step.
      let scope = target;
      if (opts.step) {
        const sel = `[data-step="${CSS.escape(String(opts.step))}"]`;
        const li = [...body.querySelectorAll("[id]")].filter((el) => el.id === "e-" + fqn).map((el) => el.querySelector(sel)).find(Boolean);
        if (li) { li.style.background = "#fff1a8"; li.scrollIntoView({ block: "center" }); scope = li; }
      }
      // Look for the quote inside the cited entry (or step) first, so a phrase that also
      // occurs elsewhere in the unit is not marked in the wrong place.
      if (opts.quote && !(scope && scope !== target && SD.highlightQuote(scope.parentElement, opts.quote))) {
        if (!(target && SD.highlightQuote(target, opts.quote))) SD.highlightQuote(body, opts.quote);
      }
    },
    close() { this.el?.classList.remove("open"); this.stack = []; },
  };

  // Highlight a verbatim quote inside rendered text. Rendered text shows references by
  // their short name and drops brackets/backticks, so both sides are reduced to letters
  // and digits (with references shortened the same way) before comparing. The smallest
  // element containing the quote wins, so a field or default is marked, not its whole entry.
  SD.highlightQuote = (root, quote) => {
    const squash = (t) => t.toLowerCase().replace(/[^a-z0-9]+/g, "");
    const shortRefs = (t) => t.replace(/\[([A-Za-z][\w.-]*)\]/g, (m, f) => (SD.E[f] ? SD.short(f) : m));
    const pieces = shortRefs(String(quote)).split(/\.\.\.|\u2026/).map(squash).filter((x) => x.length >= 6);
    if (!pieces.length) return false;
    let best = null;
    for (const el of root.querySelectorAll("p, li, td, .default, .types, .back-row .s, .conn .prose")) {
      const have = squash(el.textContent);
      if (pieces.every((x) => have.includes(x)) && (!best || have.length < best.len)) best = { el, len: have.length };
    }
    if (!best) return false;
    best.el.style.background = "#fff1a8"; best.el.scrollIntoView({ block: "center" });
    return true;
  };

  // Default click behavior: a reference opens the source panel. A page that
  // wants its own navigation sets SD.onRef before calling SD.wire().
  SD.wire = () => {
    document.addEventListener("click", (ev) => {
      const a = ev.target.closest("a.ref, .nm[data-fqn], a.nav[data-fqn]");
      if (!a || !a.dataset.fqn || !SD.E[a.dataset.fqn]) return;
      ev.preventDefault(); hideHover();
      const inPanel = !!a.closest(".sd-panel");
      if (SD.onRef && !inPanel) SD.onRef(a.dataset.fqn, a);
      else SD.panel.open(a.dataset.fqn, { quote: a.dataset.quote, step: a.dataset.step });
    });
    document.addEventListener("mouseover", (ev) => { const a = ev.target.closest("a.ref"); if (a) showHover(a); });
    document.addEventListener("mouseout", (ev) => { if (ev.target.closest("a.ref")) hideHover(); });
  };

  // ---- page chrome ---------------------------------------------------------
  SD.header = (title, thesis, uses = ["source"]) => {
    const bar = document.createElement("div"); bar.className = "sd-top";
    bar.innerHTML = `<a class="home" href="index.html">← all maps</a><span class="title">${esc(title)}</span><span class="thesis" title="${esc(thesis)}">${esc(thesis)}</span><span class="legend">${uses.map((u) => SD.label(u)).join("")}</span>`;
    document.body.prepend(bar);
  };

  // Derived (LLM-read) artifacts. Returns null when not built yet.
  SD.derived = async (name) => {
    try { const r = await fetch(`derived/${name}.json`); if (!r.ok) return null; const d = await r.json(); d.stale = d.meta?.source_hash !== SD.model.meta.source_hash; return d; } catch { return null; }
  };
  SD.provenance = (d) => !d ? "" : `<div class="small muted">${SD.label("llm")} ${esc(d.meta.model)} · ${esc((d.meta.built_at || "").slice(0, 10))} · ${d.meta.kept ?? "?"} items kept, ${d.meta.dropped ?? 0} dropped by the quote check${d.stale ? ' · <b style="color:var(--warn)">stale: the sysdef changed since this was derived</b>' : ""}</div>`;
  // A citation chip that opens the source with the quote highlighted, plus the quote itself.
  SD.cite = (c) => `${`<a class="ref" data-fqn="${esc(c.fqn)}" ${c.quote ? `data-quote="${esc(c.quote)}"` : ""} ${c.step ? `data-step="${esc(c.step)}"` : ""} style="--sub:${SD.color(c.fqn)}">${esc(SD.short(c.fqn))}${c.step ? " · step " + esc(c.step) : ""}</a>`}`;
  SD.quote = (c) => c.quote ? `<div class="quote">“${SD.inline(c.quote)}” ${SD.cite(c)}</div>` : SD.cite(c);
})();
