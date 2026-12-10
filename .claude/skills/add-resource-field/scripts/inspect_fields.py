#!/usr/bin/env python3
"""Inspect a Datadog OpenAPI spec to find fields a Terraform resource doesn't expose yet.

Subcommands:
  ops     List operations whose operationId or path matches a regex.
  op      Show the request and response body schemas of one operationId, following
          JSON:API .data/.attributes nesting down to the *Attributes schema.
  fields  List the fields of a component schema: type, required, nullable, readOnly,
          deprecated, enum, default and description. $ref and allOf are resolved.
          With --resource-file, mark each field present or MISSING.

Examples:
  inspect_fields.py --spec v2.yaml ops <path-or-name-regex>
  inspect_fields.py --spec v2.yaml op Create<Resource>
  inspect_fields.py --spec v2.yaml fields <Resource>CreateAttributes \\
      --response-schema <Resource>Attributes \\
      --resource-file datadog/fwprovider/resource_datadog_<name>.go

Requires PyYAML (pip install pyyaml).
"""
import argparse
import difflib
import re
import sys

try:
    import yaml
except ImportError:
    sys.exit("PyYAML is not installed. Run: pip install pyyaml")

HTTP_METHODS = {"get", "post", "put", "patch", "delete"}
DESCRIPTION_WIDTH = 110  # keeps one field per line pair readable in a terminal
# "Did you mean" suggestions for a mistyped name: 8 fits on one screen, and a 0.5 similarity
# cutoff still catches a missing or extra word (FooAttributes vs FooRequestAttributes).
SUGGESTION_COUNT = 8
SUGGESTION_CUTOFF = 0.5
# Request/response bodies nest data -> attributes (JSON:API), sometimes behind one extra
# wrapper, so 4 hops reaches the *Attributes schema without looping on recursive schemas.
MAX_BODY_HOPS = 4
OPERATION_ID_WIDTH = 55  # the longest v2 operationId is 54 characters
CONSTRAINT_KEYS = ("minimum", "maximum", "minLength", "maxLength", "minItems", "maxItems", "minProperties", "maxProperties", "pattern")


def load_spec(path):
    try:
        with open(path) as f:
            # The C loader is ~5x faster on the 10 MB spec; fall back if PyYAML lacks libyaml.
            spec = yaml.load(f, Loader=getattr(yaml, "CSafeLoader", yaml.SafeLoader))
    except (OSError, UnicodeDecodeError) as e:
        if not isinstance(e, FileNotFoundError):
            sys.exit(f"Cannot read spec {path}: {e}")
        sys.exit(f"Spec not found: {path}. Download it first with curl (see the skill's reference/openapi.md).")
    except yaml.YAMLError as e:
        sys.exit(f"Spec {path} is not valid YAML (truncated download?): {e}")
    if not isinstance(spec, dict) or "paths" not in spec or "components" not in spec:
        sys.exit(f"{path} does not look like an OpenAPI spec (no 'paths'/'components').")
    return spec


def schemas(spec):
    return spec["components"].get("schemas", {})


def require_schema(spec, name):
    if name in schemas(spec):
        return schemas(spec)[name]
    close = difflib.get_close_matches(name, schemas(spec).keys(), n=SUGGESTION_COUNT, cutoff=SUGGESTION_CUTOFF)
    hint = f" Closest names: {', '.join(close)}" if close else ""
    sys.exit(f"Schema {name!r} not found in components.schemas.{hint}")


def resolve(spec, node):
    """Follow $ref chains. Returns (schema, last referenced name or None)."""
    name, seen = None, set()
    while isinstance(node, dict) and "$ref" in node:
        name = node["$ref"].rsplit("/", 1)[-1]
        if name in seen:  # self-referential schema; stop instead of looping
            break
        seen.add(name)
        if name not in schemas(spec):
            sys.exit(f"Broken $ref {node['$ref']!r}: no such schema. Is the spec complete?")
        node = schemas(spec)[name]
    return node, name


def merged_properties(spec, schema):
    """Return (properties, required) with allOf members merged in."""
    schema, _ = resolve(spec, schema)
    props = dict(schema.get("properties") or {})
    required = set(schema.get("required") or [])
    for member in schema.get("allOf") or []:
        p, r = merged_properties(spec, member)
        props.update(p)
        required |= r
    return props, required


def describe_type(spec, node):
    """Return (type label, resolved schema, schema name)."""
    node, name = resolve(spec, node)
    for key in ("oneOf", "anyOf"):
        if key in node:
            alts = [resolve(spec, a)[1] or a.get("type", "?") for a in node[key]]
            return f"oneOf[{', '.join(alts)}]", node, name
    t = node.get("type")
    if t == "array":
        inner, _, inner_name = describe_type(spec, node.get("items", {}))
        return f"array<{inner_name or inner}>", node, name
    if t == "object" or (t is None and "properties" in node):
        extra = node.get("additionalProperties")
        if isinstance(extra, dict) and not node.get("properties"):
            inner, _, inner_name = describe_type(spec, extra)
            return f"map<{inner_name or inner}>", node, name
        return "object", node, name
    fmt = node.get("format")
    return (f"{t}({fmt})" if fmt else (t or "any")), node, name


def short(text, full=False):
    text = " ".join(str(text or "").split())
    if full or len(text) <= DESCRIPTION_WIDTH:
        return text
    return text[: DESCRIPTION_WIDTH - 1] + "…"


def snake_case(name):
    """isEnabled -> is_enabled, HTTPHeaders -> http_headers; snake_case names are unchanged."""
    return re.sub(r"(?<=[a-z0-9])(?=[A-Z])|(?<=[A-Z])(?=[A-Z][a-z]{2,})", "_", name).lower()


def singular(name):
    """queries -> query, cases -> case: plural API arrays are often singular repeated blocks."""
    if name.endswith("ies"):
        return name[:-3] + "y"
    if name.endswith("s") and not name.endswith(("ss", "us")):
        return name[:-1]
    return name


def presence(go_src, field):
    """'present ' if the field's quoted API name is in the Go source, 'present(<name>) ' if its
    snake_case or singular snake_case form is (verify those by hand), else 'MISSING '."""
    if go_src is None:
        return ""
    snake = snake_case(field)
    for name in dict.fromkeys((field, snake, singular(snake))):
        if re.search(r'"' + re.escape(name) + r'"', go_src):
            return "present " if name == field else f"present({name}) "
    return "MISSING "


def flag_list(prop, node, field, required):
    flags = []
    if field in required:
        flags.append("required")
    for key in ("nullable", "readOnly", "deprecated"):
        if node.get(key) or prop.get(key):
            flags.append(key)
    if "default" in node:
        flags.append(f"default={node['default']!r}")
    for key in CONSTRAINT_KEYS:  # spec constraints worth turning into validators
        if key in node:
            flags.append(f"{key}={node[key]}")
    return flags


def print_variants(spec, node, go_src, depth, indent, seen, full_desc=False):
    pad = "  " * indent
    for variant in node.get("oneOf") or node.get("anyOf") or []:
        vnode, vname = resolve(spec, variant)
        print(f"{pad}variant {vname or '<inline>'}:")
        if vname not in seen and (vnode.get("properties") or vnode.get("allOf")):
            print_fields(spec, vnode, go_src, depth, indent + 1, None, seen | {vname}, full_desc)


def print_fields(spec, schema, go_src, depth, indent=0, response_props=None, seen=frozenset(), full_desc=False):
    schema, _ = resolve(spec, schema)
    if (schema.get("oneOf") or schema.get("anyOf")) and not schema.get("properties"):
        print_variants(spec, schema, go_src, depth, indent, seen, full_desc)  # the schema itself is a union
        return
    props, required = merged_properties(spec, schema)
    pad = "  " * indent
    for field in sorted(props):
        label, node, name = describe_type(spec, props[field])
        flags = flag_list(props[field], node, field, required)
        if response_props is not None and field not in response_props:
            flags.append("NOT-IN-RESPONSE")
        print(f"{pad}{presence(go_src, field)}{field}: {label}{' -> ' + name if name else ''} [{', '.join(flags)}]")
        enum = node.get("enum")
        child, child_name = node, name
        if label.startswith("array<"):
            child, child_name = resolve(spec, node.get("items", {}))
            enum = enum or child.get("enum")
        if enum:
            print(f"{pad}    enum: {enum}")
        desc = props[field].get("description") or node.get("description")
        if desc:
            print(f"{pad}    desc: {short(desc, full_desc)}")
        expandable = child.get("properties") or child.get("allOf")
        variants = child.get("oneOf") or child.get("anyOf")
        if (expandable or variants) and child_name not in seen:
            if depth <= 1:
                print(f"{pad}    … not expanded (raise --depth, or run: fields {child_name or field})")
            elif variants:
                print_variants(spec, child, go_src, depth - 1, indent + 2, seen | {child_name}, full_desc)
            else:
                print_fields(spec, child, go_src, depth - 1, indent + 2, None, seen | {child_name}, full_desc)


def body_schema(holder):
    content = (holder or {}).get("content", {})
    media = content.get("application/json") or next(iter(content.values()), None)
    return media.get("schema") if media else None


def attribute_chain(spec, schema, max_hops=MAX_BODY_HOPS):
    """Render e.g. 'XRequest .data -> XData .attributes -> XAttributes'."""
    node, name = resolve(spec, schema)
    parts = [name or "<inline>"]
    for _ in range(max_hops):
        props, _ = merged_properties(spec, node)
        key = "data" if "data" in props else "attributes" if "attributes" in props else None
        if key is None:
            break
        node, nxt_name = resolve(spec, props[key])
        suffix = ""
        if node.get("type") == "array":  # inline, or a named list schema such as XDataList
            list_name = nxt_name
            node, nxt_name = resolve(spec, node.get("items", {}))
            suffix = f" (items of {list_name})" if list_name else "[]"
        parts.append(f".{key} -> {nxt_name or '<inline>'}{suffix}")
    return " ".join(parts)


def iter_ops(spec):
    for path, item in spec["paths"].items():
        for method, op in (item or {}).items():
            if method in HTTP_METHODS and isinstance(op, dict):
                yield path, method, op


def cmd_ops(spec, args):
    pattern = args.compiled_pattern
    hits = [(op.get("operationId", ""), m, p) for p, m, op in iter_ops(spec)
            if pattern.search(op.get("operationId", "")) or pattern.search(p)]
    if not hits:
        sys.exit(f"No operations match {args.pattern!r}. Try a shorter pattern, e.g. one word of the path.")
    for oid, method, path in hits:
        print(f"{oid:{OPERATION_ID_WIDTH}} {method.upper():6} {path}")


def cmd_op(spec, args):
    ops = {op.get("operationId"): (p, m, op) for p, m, op in iter_ops(spec)}
    if args.operation_id not in ops:
        close = difflib.get_close_matches(args.operation_id, [k for k in ops if k], n=SUGGESTION_COUNT, cutoff=SUGGESTION_CUTOFF)
        hint = f" Closest: {', '.join(close)}" if close else " Use the 'ops' subcommand to search."
        sys.exit(f"operationId {args.operation_id!r} not found.{hint}")
    path, method, op = ops[args.operation_id]
    print(f"{args.operation_id}: {method.upper()} {path}")
    if op.get("tags"):
        print(f"tags: {op['tags']}")
    req = body_schema(op.get("requestBody"))
    if req:
        print(f"request:  {attribute_chain(spec, req)}")
    for code in ("200", "201", "202"):
        schema = body_schema(op.get("responses", {}).get(code))
        if schema:
            print(f"response {code}: {attribute_chain(spec, schema)}")


def cmd_fields(spec, args):
    request = require_schema(spec, args.schema)
    go_src = None
    if args.resource_file:
        chunks = []
        for path in args.resource_file:
            try:
                with open(path) as f:
                    chunks.append(f.read())
            except FileNotFoundError:
                sys.exit(f"Resource file not found: {path}")
            except (OSError, UnicodeDecodeError) as e:
                sys.exit(f"Cannot read resource file {path}: {e}")
        go_src = "\n".join(chunks)
    response_props = None
    if args.response_schema:
        response_props, _ = merged_properties(spec, require_schema(spec, args.response_schema))
    print(f"# {args.schema}" + (f" (response: {args.response_schema})" if args.response_schema else ""))
    if go_src is not None:
        print("# present = quoted API name found in the resource file(s); present(<name>) = its snake_case or singular form found;\n# MISSING = neither. Verify common names and present(<name>) rows by hand")
    print_fields(spec, request, go_src, args.depth, response_props=response_props,
                 seen=frozenset({args.schema}), full_desc=args.full_desc)
    if response_props is not None:
        request_props, _ = merged_properties(spec, request)
        extra = sorted(set(response_props) - set(request_props) - {"id"})
        if extra:
            print("\n# Response-only fields (Terraform: Computed only):")
            for field in extra:
                label, _, name = describe_type(spec, response_props[field])
                print(f"{presence(go_src, field)}{field}: {label}{' -> ' + name if name else ''}")


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("--spec", required=True, help="path to a Datadog v1 or v2 openapi.yaml")
    sub = parser.add_subparsers(dest="cmd", required=True)
    p = sub.add_parser("ops", help="search operations")
    p.add_argument("pattern", help="regex matched against operationId and path")
    p = sub.add_parser("op", help="show request/response schemas of an operation")
    p.add_argument("operation_id")
    p = sub.add_parser("fields", help="list fields of a schema")
    p.add_argument("schema", help="component schema name, usually the request *Attributes schema")
    p.add_argument("--response-schema", help="response *Attributes schema; flags NOT-IN-RESPONSE and response-only fields")
    p.add_argument("--resource-file", nargs="+", help="Go file(s) holding the resource schema, to mark present/MISSING")
    p.add_argument("--depth", type=int, default=2,
                   help="levels of nested objects to expand (default 2: top-level fields and their children)")
    p.add_argument("--full-desc", action="store_true",
                   help="print descriptions in full instead of truncating them; use on the fields you will add")
    args = parser.parse_args()
    # Check cheap arguments before the slow spec load.
    if args.cmd == "ops":
        try:
            args.compiled_pattern = re.compile(args.pattern, re.I)
        except re.error as e:
            sys.exit(f"Invalid regex {args.pattern!r}: {e}")
    if args.cmd == "fields" and args.depth < 1:
        parser.error("--depth must be at least 1")
    spec = load_spec(args.spec)
    {"ops": cmd_ops, "op": cmd_op, "fields": cmd_fields}[args.cmd](spec, args)


if __name__ == "__main__":
    main()
