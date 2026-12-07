import sys, re, yaml, pathlib
root = pathlib.Path(sys.argv[1])
FIELDS = {"system","component","description","external","must","must_not","components","connects_to","data","behavior","config","actors"}
ENTRY = {"description","type","fields","default"}
names, refs, problems, stats = {}, [], [], {}
def words(t): return len(str(t or "").split())
def strings(x):
    if isinstance(x, str): yield x
    elif isinstance(x, dict):
        for v in x.values(): yield from strings(v)
def check_entry(e, src, where):
    if isinstance(e, dict):
        for k in e:
            if k not in ENTRY: problems.append(f"{src}: {where}: unknown entry key {k}")
        for fn, f in (e.get("fields") or {}).items(): check_entry(f, src, f"{where}.{fn}")
    elif not isinstance(e, (str,int,float)): problems.append(f"{src}: {where}: bad entry")
def walk(layer, fqn, unit, src):
    names.setdefault(fqn, set()).add(layer)
    s = stats.setdefault(layer, dict(units=0, desc_words=0, other_words=0, reqs=0, conns=0, data=0, schema=0, behavior=0, config=0, steps_in_behavior=0, steps_in_desc=0))
    s["units"] += 1
    for k in unit:
        if k not in FIELDS: problems.append(f"{src}: unknown field {k}")
    local = set((unit.get("components") or {}))
    for f in ("must","must_not","data","behavior","config"):
        for r, e in (unit.get(f) or {}).items():
            if r in local: problems.append(f"{src}: name {r} used twice in {fqn}")
            local.add(r); names.setdefault(f"{fqn}.{r}", set()).add(layer)
            key = "reqs" if f.startswith("must") else f
            s[key] += 1
            if f in ("data","config"):
                check_entry(e, src, f"{fqn}.{r}")
                if isinstance(e, dict) and (e.get("fields") or e.get("type")): s["schema"] += 1
            elif not isinstance(e, str): problems.append(f"{src}: {fqn}.{r} must be prose")
            if f == "behavior": s["steps_in_behavior"] += len(re.findall(r"(?m)^\s*\d+\. ", e))
            s["other_words"] += sum(words(t) for t in strings(e))
    for a, e in (unit.get("actors") or {}).items():
        if a in local: problems.append(f"{src}: name {a} used twice in {fqn}")
        local.add(a); names.setdefault(f"{fqn}.{a}", set()).add(layer); s["actors"] = s.get("actors",0)+1
        if isinstance(e, dict):
            for k in e:
                if k not in ("description","connects_to"): problems.append(f"{src}: actor {a}: unknown key {k}")
            for t in (e.get("connects_to") or {}): refs.append((src, f"{fqn}.{a}", t))
    for t, d in (unit.get("connects_to") or {}).items():
        refs.append((src, fqn, t)); s["conns"] += 1; s["other_words"] += words(d)
    d = unit.get("description") or ""
    s["desc_words"] += words(d); s["steps_in_desc"] += len(re.findall(r"(?m)^\s*\d+\. ", d))
    for f in ("description","must","must_not","data","behavior","config","connects_to","actors"):
        for t in strings(unit.get(f)):
            for m in re.findall(r"\[([A-Za-z][\w.-]*)\]", t): refs.append((src, fqn, m))
    for c, body in (unit.get("components") or {}).items():
        cf = f"{fqn}.{c}"
        if body is None:
            if not (root/layer/(cf.replace(".","/")+".yaml")).exists(): problems.append(f"{src}: no file for {cf}")
        else: walk(layer, cf, body, src)
nfiles = 0
for layer in ("hl","fsl"):
    for p in sorted((root/layer).rglob("*.yaml")):
        nfiles += 1
        u = yaml.safe_load(p.read_text()); fqn = u.get("system") or u.get("component")
        if (root/layer/(fqn.replace(".","/")+".yaml")) != p: problems.append(f"{p}: name {fqn} does not match path")
        walk(layer, fqn, u, str(p.relative_to(root)))
for src, frm, t in refs:
    if t not in names: problems.append(f"{src}: unresolved reference {t} (in {frm})")
print("files:", nfiles, " names:", len(names), " references:", len(refs))
for l, s in stats.items(): print(l, s)
alltext = " ".join(re.sub(r"\s+"," ",p.read_text()) for p in root.rglob("*.yaml"))
print("step-number references:", re.findall(r"step \d+ of \[[^\]]+\]|back to step \d+", alltext))
print("problems:", problems or "none")
