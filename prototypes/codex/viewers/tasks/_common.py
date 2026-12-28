"""Helpers shared by derive tasks."""


def subsystems(model):
    root = next(f for f, e in model["entities"].items() if not e["owner"])
    return [f for f in model["entities"][root]["layers"]["hl"]["components"]]


def under(fqn, prefix):
    return fqn == prefix or fqn.startswith(prefix + ".")


def names(model, prefix, kinds, layer="fsl"):
    return [f for f, e in model["entities"].items() if under(f, prefix) and e["layers"].get(layer, {}).get("kind") in kinds]
