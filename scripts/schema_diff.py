#!/usr/bin/env python3
"""Compare two dashboard schema dumps and render the changes for a PR comment.

Each dump is the JSON that `go run ./scripts/dashboard-terraform-sync/spectree` prints:
a sorted list of {"path": ..., "attrs": {...}} records, one per HCL path.

The script matches records by path, labels each change Additive, Check,
Breaking or Docs, groups identical changes across widgets, and writes:

  * a JSON summary (`--json`) with the changes and the minimum review level;
  * a Markdown section (`--markdown`) with a text tree of each changed block,
    showing the new fields next to the existing ones and what each is for,
    and the full table in a collapsed section.

It never calls an LLM, and the same two dumps always give the same output.

Usage:
  schema_diff.py --base base.json --head head.json [--base-sha SHA] [--head-sha SHA]
                 [--changed-files files.txt] --json schema-diff.json --markdown schema-diff.md
"""

import argparse
import json
import re
import sys

ADDITIVE = "Additive"
CHECK = "Check"
BREAKING = "Breaking"
DOCS = "Docs"
ORDER = {BREAKING: 0, CHECK: 1, ADDITIVE: 2, DOCS: 3}
MARK = {BREAKING: "!", CHECK: "~", ADDITIVE: "+", DOCS: "·"}

MAX_TREE_LINES = 150
MAX_SIBLINGS = 6  # existing fields listed with their description; the rest by name
MAX_CHARS = 60000  # GitHub's comment limit is 65,536; leave room for the rest

# Attributes whose change alters the payload or plan for existing configs.
BEHAVIOR_ATTRS = {"OmitEmpty", "PreserveZero", "Default", "NullOnClear"}
# Attributes whose change keeps configs working but changes behavior.
CHECK_ATTRS = {"Deprecated", "Computed", "SchemaOnly", "IgnoreChanges"}
# Attributes whose change breaks state, the API payload or forces replacement.
BREAKING_ATTRS = {"Type", "JSONKey", "JSONPath", "UseSet", "JSONType"}

# Attributes that only describe a field. Doc is the description text, which
# the tree shows; the Description hash is what the diff compares.
TEXT_ATTRS = {"Doc"}

# Files whose changes the tree can't show.
ENGINE_FILES = ("datadog/dashboardmapping/engine.go", "datadog/dashboardmapping/schema_gen.go")
HAND_WRITTEN_FILES = ("datadog/resource_datadog_dashboard_v2.go", "datadog/resource_datadog_powerpack_v2.go")


def load(path):
    with open(path) as f:
        return {r["path"]: r.get("attrs", {}) for r in json.load(f)}


def spec(attrs):
    """The attributes the rules compare: everything but the description text."""
    return {k: v for k, v in attrs.items() if k not in TEXT_ATTRS}


def is_true(attrs, name):
    return attrs.get(name) == "true"


def values(attrs):
    raw = attrs.get("ValidValues")
    return json.loads(raw) if raw else []


def classify_added(path, attrs, added):
    """Level and detail for a path that only exists in the head dump."""
    parent = path.rsplit(".", 1)[0]
    kind = attrs.get("Type", "")
    if kind == "widget":
        return ADDITIVE, "new widget type"
    if parent in added:
        return ADDITIVE, "inside a new block"
    if is_true(attrs, "Required"):
        return BREAKING, "new required %s in an existing block" % kind
    risky = [a for a in ("Default", "NullOnClear") if a in attrs]
    if is_true(attrs, "PreserveZero"):
        risky.append("PreserveZero")
    if not is_true(attrs, "OmitEmpty") and kind not in ("block", "block_list", "one_of") and not is_true(attrs, "Computed"):
        risky.append("OmitEmpty: false")
    if risky:
        return CHECK, "new optional %s with %s" % (kind, ", ".join(risky))
    detail = "new optional %s" % kind
    if "JSONKey" in attrs:
        detail += ", JSON key %s" % json.loads(attrs["JSONKey"])
    return ADDITIVE, detail


def classify_changed(before, after):
    """Level and detail for a path whose attributes changed."""
    level, details = DOCS, []

    def bump(new_level, detail):
        nonlocal level
        if ORDER[new_level] < ORDER[level]:
            level = new_level
        details.append(detail)

    for name in sorted(set(before) | set(after)):
        old, new = before.get(name), after.get(name)
        if old == new:
            continue
        if name == "Description":
            details.append("description")
        elif name == "ValidValues":
            removed = [v for v in values(before) if v not in values(after)]
            added = [v for v in values(after) if v not in values(before)]
            if removed:
                bump(BREAKING, "removed enum value: " + ", ".join(removed))
            if added:
                bump(ADDITIVE, "new enum value: " + ", ".join(added))
            if not before.get("ValidValues"):
                bump(CHECK, "now validated against an enum")
        elif name == "Required":
            if new == "true":
                bump(BREAKING, "optional to required")
            else:
                bump(CHECK, "required to optional")
        elif name in BREAKING_ATTRS:
            bump(BREAKING, "%s %s to %s" % (name, old or "unset", new or "unset"))
        elif name == "MaxItems":
            old_n, new_n = int(old or 0), int(new or 0)
            lower = new_n != 0 and (old_n == 0 or new_n < old_n)
            bump(BREAKING if lower else CHECK, "MaxItems %s to %s" % (old or "unset", new or "unset"))
        elif name == "MinItems":
            higher = int(new or 0) > int(old or 0)
            bump(BREAKING if higher else CHECK, "MinItems %s to %s" % (old or "unset", new or "unset"))
        elif name == "ForceNew":
            bump(BREAKING if new == "true" else CHECK, "ForceNew %s" % ("added" if new else "removed"))
        elif name in BEHAVIOR_ATTRS or name in CHECK_ATTRS:
            bump(CHECK, "%s %s to %s" % (name, old or "unset", new or "unset"))
        else:
            # An attribute the rules don't know, including new FieldSpec fields.
            bump(CHECK, "%s changed" % name)
    return level, "; ".join(details)


def compare(base, head):
    """Return the list of changes between two dumps, without grouping."""
    added = {p for p in head if p not in base}
    removed = {p for p in base if p not in head}
    changes = []
    for path in sorted(added):
        if path.rsplit(".", 1)[0] in added:
            continue  # shown through its new parent
        level, detail = classify_added(path, spec(head[path]), added)
        nested = sum(1 for p in added if p.startswith(path + "."))
        if nested:
            detail += " (%d nested fields)" % nested
        changes.append({"level": level, "path": path, "change": detail})
    for path in sorted(removed):
        if path.rsplit(".", 1)[0] in removed:
            continue
        changes.append({"level": BREAKING, "path": path, "change": "removed"})
    for path in sorted(set(base) & set(head)):
        if spec(base[path]) != spec(head[path]):
            level, detail = classify_changed(spec(base[path]), spec(head[path]))
            changes.append({"level": level, "path": path, "change": detail})
    return changes


def split_widget(path):
    """('scatterplot_definition', 'request.x') for 'widget.scatterplot_definition.request.x'."""
    parts = path.split(".")
    if parts[0] == "widget" and len(parts) > 2 and parts[1].endswith("_definition"):
        return parts[1], ".".join(parts[2:])
    return None, path


def group(changes):
    """Show a change that is identical in several widgets once, with the widget list."""
    buckets = {}
    for c in changes:
        widget, rest = split_widget(c["path"])
        key = (c["level"], rest if widget else c["path"], c["change"], widget is not None)
        buckets.setdefault(key, []).append(widget)
    grouped = []
    for (level, rest, change, in_widget), widgets in buckets.items():
        if in_widget and len(widgets) > 1:
            grouped.append({"level": level, "path": "widget.*." + rest, "change": change, "widgets": sorted(widgets)})
        elif in_widget:
            grouped.append({"level": level, "path": "widget.%s.%s" % (widgets[0], rest), "change": change, "widgets": widgets})
        else:
            grouped.append({"level": level, "path": rest, "change": change, "widgets": []})
    grouped.sort(key=lambda c: (ORDER[c["level"]], c["path"]))
    return grouped


def min_level(changes, notes):
    if notes or any(c["level"] in (BREAKING, CHECK) for c in changes):
        return "needs-review"
    return "low"


def notes_for(changed_files):
    notes = []
    engine = [f for f in changed_files if f in ENGINE_FILES]
    if engine:
        notes.append("Engine code changed (%s). The tree doesn't cover it." % ", ".join(sorted(engine)))
    hand = [f for f in changed_files if f in HAND_WRITTEN_FILES]
    if hand:
        notes.append("Hand-written schema code changed (%s). The tree doesn't cover it." % ", ".join(sorted(hand)))
    return notes


# Phrases in a spec description that tie a field to one value of another
# field, such as "Usable only with `issue_stream`".
CONDITION = re.compile(r"(?:only with|for the|[Rr]equired if `\w+` is) `([^`]+)`")


def short_doc(attrs, width=60):
    """The first sentence of a field's description, cut to width."""
    doc = " ".join(attrs.get("Doc", "").split())
    doc = re.split(r"(?<=[.!?])\s", doc, 1)[0].rstrip(".")
    return doc if len(doc) <= width else doc[:width - 1].rstrip() + "…"


def describe(attrs, width=60, with_values=False):
    """What a field is for: its description, or its allowed values when it has none.

    with_values adds the allowed values after the description, for changed fields.
    """
    vals = values(attrs)
    choices = " | ".join(vals[:6]) + (" | …" if len(vals) > 6 else "")
    doc = short_doc(attrs, width)
    if vals and (with_values or not doc):
        doc = "%s: %s" % (short_doc(attrs, 40), choices) if doc else choices
    return doc if len(doc) <= width + 20 else doc[:width + 19].rstrip() + "…"


def condition(attrs):
    m = CONDITION.search(attrs.get("Doc", ""))
    return m.group(1) if m else ""


def label(path):
    """'list_stream_definition › request › query' for 'widget.list_stream_definition.request.query'."""
    parts = path.split(".")
    if parts[0] == "widget" and len(parts) > 1:
        parts = parts[1:]
    return " › ".join(parts)


def concrete_paths(c):
    if c["path"].startswith("widget.*."):
        rest = c["path"][len("widget.*."):]
        return ["widget.%s.%s" % (w, rest) for w in c["widgets"]]
    return [c["path"]]


def tree(changes, head):
    """One text tree per changed block: its existing fields, then the changes.

    Blocks that get the same changes, because they share a FieldSpec list or
    the change is in several widgets, are drawn once with the others listed.
    """
    by_parent = {}
    for c in changes:
        if c["level"] == DOCS:
            continue
        for path in concrete_paths(c):
            parent, _, leaf = path.rpartition(".")
            by_parent.setdefault(parent, {})[leaf] = c
    same = {}
    for parent, fields in sorted(by_parent.items()):
        key = tuple(sorted((leaf, c["level"], c["change"]) for leaf, c in fields.items()))
        same.setdefault(key, []).append(parent)

    blocks = []
    for parents in same.values():
        parent, others = parents[0], parents[1:]
        fields = by_parent[parent]
        siblings = sorted(p.rpartition(".")[2] for p in head if p.rpartition(".")[0] == parent)
        existing = [s for s in siblings if s not in fields]
        shown_existing = [] if parent == "widget" else existing[:MAX_SIBLINGS]
        width = max(len(s) for s in shown_existing + list(fields)) + 2
        lines = [label(parent) if parent else "(top level)", "│"]
        if existing and parent == "widget":
            lines += ["│  %d existing widgets" % len(existing), "│"]
        elif existing:
            lines.append("│  existing")
            for s in shown_existing:
                lines.append("├── %s%s" % (s.ljust(width + 2), describe(head.get(parent + "." + s, {}))))
            rest = existing[MAX_SIBLINGS:]
            if rest:
                lines.append("├── " + ", ".join(rest))
            lines.append("│")

        groups = {}
        for leaf, c in sorted(fields.items()):
            attrs = head.get(parent + "." + leaf, {})
            groups.setdefault("" if c["change"] == "removed" else condition(attrs), []).append((leaf, c, attrs))
        items = []
        for cond in sorted(groups, key=lambda k: (k != "", k)):
            rows = groups[cond]
            title = "changes" if all(c["level"] != ADDITIVE for _, c, _ in rows) else "new"
            items.append(("│  %s: only with `%s`" % (title, cond)) if cond else "│  %s" % title)
            for leaf, c, attrs in rows:
                mark = "-" if c["change"] == "removed" else MARK[c["level"]]
                text = "removed" if c["change"] == "removed" else describe(attrs, with_values=True)
                if c["level"] in (BREAKING, CHECK):
                    text += "   ⚠ " + c["change"]
                items.append(("ROW", "%s %s" % (mark, leaf.ljust(width)), text))
            items.append("│")
        items.pop()
        rows = [i for i in items if isinstance(i, tuple)]
        for i in items:
            if isinstance(i, tuple):
                branch = "└── " if i is rows[-1] else "├── "
                lines.append(branch + i[1] + i[2])
            else:
                lines.append(i)
        if others:
            shown = ", ".join(label(o) for o in others[:5])
            if len(others) > 5:
                shown += " and %d more" % (len(others) - 5)
            lines += ["", "Same change in: " + shown]
        blocks.append("\n".join(lines))
    return "\n\n".join(blocks)


def render(changes, notes, base_sha="", head_sha="", head=None):
    counts = {lvl: sum(1 for c in changes if c["level"] == lvl) for lvl in ORDER}
    out = ["### Terraform schema changes", ""]
    if not changes:
        out.append("No schema change.")
    else:
        summary = "%d breaking, %d to check, %d additive" % (counts[BREAKING], counts[CHECK], counts[ADDITIVE])
        if counts[DOCS]:
            summary += ", %d description only" % counts[DOCS]
        if base_sha and head_sha:
            summary += ". Base %s, head %s" % (base_sha[:7], head_sha[:7])
        out += [summary + ".", ""]
        text = tree(changes, head or {})
        lines = text.count("\n") + 1 if text else 0
        if 0 < lines <= MAX_TREE_LINES:
            out += ["```text", text, "```", ""]
        elif lines > MAX_TREE_LINES:
            out += ["The tree has %d lines, more than %d, so only the table is shown." % (lines, MAX_TREE_LINES), ""]
        checks = [c for c in changes if c["level"] in (BREAKING, CHECK)]
        if checks:
            out.append("**Check:**")
            out += ["- %s `%s`: %s" % (c["level"], c["path"], c["change"]) for c in checks]
            out.append("")
        out += ["<details><summary>All changes</summary>", "",
                "| Level | Terraform path | Change |", "| --- | --- | --- |"]
        for c in changes:
            path = c["path"]
            if len(c["widgets"]) > 1:
                path += " (%d widgets: %s)" % (len(c["widgets"]), ", ".join(c["widgets"]))
            out.append("| %s | `%s` | %s |" % (c["level"], path, c["change"].replace("|", "\\|")))
        out += ["", "</details>"]
    if notes:
        out.append("")
        out += notes
    text = "\n".join(out) + "\n"
    if len(text) > MAX_CHARS:
        text = text[:MAX_CHARS] + "\n\nTruncated: the full list is in schema-diff.json.\n"
    return text


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--base", required=True)
    parser.add_argument("--head", required=True)
    parser.add_argument("--base-sha", default="")
    parser.add_argument("--head-sha", default="")
    parser.add_argument("--changed-files", help="file with one changed path per line")
    parser.add_argument("--json", required=True)
    parser.add_argument("--markdown", required=True)
    args = parser.parse_args(argv)

    changed = []
    if args.changed_files:
        with open(args.changed_files) as f:
            changed = [line.strip() for line in f if line.strip()]
    notes = notes_for(changed)

    try:
        base = load(args.base)
    except (OSError, ValueError) as err:
        result = {"min_level": "needs-review", "error": "couldn't read the base dump: %s" % err, "changes": []}
        md = "### Terraform schema changes\n\nThe base commit's schema couldn't be read, so there's no tree.\n"
    else:
        head = load(args.head)
        changes = group(compare(base, head))
        result = {"min_level": min_level(changes, notes), "changes": changes, "notes": notes,
                  "counts": {lvl: sum(1 for c in changes if c["level"] == lvl) for lvl in ORDER}}
        md = render(changes, notes, args.base_sha, args.head_sha, head)

    with open(args.json, "w") as f:
        json.dump(result, f, indent=2)
        f.write("\n")
    with open(args.markdown, "w") as f:
        f.write(md)
    return 0


if __name__ == "__main__":
    sys.exit(main())
