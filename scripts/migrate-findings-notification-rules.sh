#!/usr/bin/env bash
#
# Migrate security findings notification rules from the legacy
# datadog_security_notification_rule resource to
# datadog_security_findings_notification_rule.
#
# The script reads the terraform state and the rules API, then creates new
# files. It never changes anything on the server, never runs apply, and
# never modifies existing files.
#
#   findings-migration.tf           removed and import blocks, delete after apply
#   findings-notification-rules.tf  the new rules, keep
#
# Signal rules (security_signals) are not touched.

set -euo pipefail
umask 077

PROG="${0##*/}"
nl='
'

die() {
  printf '%s: error: %s\n' "$PROG" "$*" >&2
  exit 1
}

usage() {
  cat <<'EOF'
Usage: migrate-findings-notification-rules.sh [--module ADDRESS=DIR] ...

Migrate findings notification rules to the new resource.
Run it from the terraform workspace that holds the rules.

New resources are written to the root module by default.
To write a module's rules inside the module itself, pass its address
and directory:

  --module module.security=./security

When --module is used, every module that has findings rules must be
mapped this way. Unmapped ones are listed in an error.

Needs: terraform 1.7 or later (initialized workspace with state), jq, curl.
Needs: DD_API_KEY and DD_APP_KEY in the environment.
Optional: DD_SITE (default datadoghq.com). One of: datadoghq.com,
us3.datadoghq.com, us5.datadoghq.com, ap1.datadoghq.com, datadoghq.eu,
ddog-gov.com.
EOF
}

# ---------------------------------------------------------------- arguments

module_addrs=()
module_dirs=()
saw_module=0

while [ $# -gt 0 ]; do
  case "$1" in
    --module)
      [ $# -ge 2 ] || die "--module needs ADDRESS=DIR"
      value="$2"
      shift 2
      ;;
    --module=*)
      value="${1#--module=}"
      shift
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      die "unknown argument: $1"
      ;;
  esac
  case "$value" in
    *=*) ;;
    *) die "--module needs ADDRESS=DIR, got: $value" ;;
  esac
  addr="${value%%=*}"
  dir="${value#*=}"
  case "$addr" in
    module.*) ;;
    *) die "module address must start with 'module.', got: $addr" ;;
  esac
  case "$addr" in
    *[!a-zA-Z0-9_.\"\'\[\]-]*) die "invalid module address: $addr" ;;
  esac
  [ -n "$dir" ] || die "empty directory for module: $addr"
  [ -d "$dir" ] || die "directory does not exist: $dir"
  i=0
  while [ $i -lt ${#module_addrs[@]} ]; do
    [ "${module_addrs[$i]}" = "$addr" ] && die "module mapped twice: $addr"
    i=$((i + 1))
  done
  module_addrs+=("$addr")
  module_dirs+=("$dir")
  saw_module=1
done

# The script handles credentials: never trace the shell from here on.
{ set +x; } 2>/dev/null

# ------------------------------------------------------------- dependencies

for cmd in terraform jq curl; do
  command -v "$cmd" >/dev/null 2>&1 || die "missing command: $cmd"
done

[ -n "${DD_API_KEY:-}" ] || die "DD_API_KEY is not set"
[ -n "${DD_APP_KEY:-}" ] || die "DD_APP_KEY is not set"
case "$DD_API_KEY$DD_APP_KEY" in
  *[!a-zA-Z0-9._-]*) die "DD_API_KEY and DD_APP_KEY must not contain spaces, quotes, or newlines" ;;
esac

site="${DD_SITE:-datadoghq.com}"
case "$site" in
  datadoghq.com|us3.datadoghq.com|us5.datadoghq.com|ap1.datadoghq.com|datadoghq.eu|ddog-gov.com) ;;
  *) die "DD_SITE must be one of the Datadog sites, got: $site" ;;
esac

# terraform 1.7 introduced the removed and import blocks the script emits.
tver=$(terraform version -json 2>/dev/null | jq -r '.terraform_version // empty' 2>/dev/null) \
  || tver=""
[ -n "$tver" ] || die "cannot read the terraform version. terraform 1.7 or later is required."
tmaj=${tver%%.*}
trest=${tver#*.}
tmin=${trest%%.*}
if [ "$tmaj" -lt 1 ] || { [ "$tmaj" -eq 1 ] && [ "$tmin" -lt 7 ]; }; then
  die "terraform 1.7 or later is required, found: $tver"
fi

# ---------------------------------------------------------------- module map

module_map='{}'
i=0
while [ $i -lt ${#module_addrs[@]} ]; do
  module_map=$(jq -cn --argjson prev "$module_map" \
    --arg k "${module_addrs[$i]}" --arg v "${module_dirs[$i]}" \
    '$prev + {($k): $v}') || die "internal error: module map"
  i=$((i + 1))
done

# ----------------------------------------------------------------- temp dir

tmpdir=$(mktemp -d "${TMPDIR:-/tmp}/findings-migration.XXXXXX") \
  || die "cannot create temp dir"
cleanup() { rm -rf "$tmpdir"; }
trap cleanup EXIT
trap 'cleanup; trap - EXIT; exit 129' HUP
trap 'cleanup; trap - EXIT; exit 128' QUIT
trap 'cleanup; trap - EXIT; exit 130' INT
trap 'cleanup; trap - EXIT; exit 131' PIPE
trap 'cleanup; trap - EXIT; exit 143' TERM

# -------------------------------------------------------------------- state

if ! terraform show -json >"$tmpdir/state.json" 2>"$tmpdir/state.err"; then
  cat "$tmpdir/state.err" >&2
  die "terraform show failed. Run from an initialized terraform workspace."
fi

state_rules=$(jq '[.. | objects
  | select(.type? == "datadog_security_notification_rule")
  | select(.values.selectors?.trigger_source? == "security_findings")] | length' \
  "$tmpdir/state.json")

if [ "$state_rules" -eq 0 ]; then
  printf 'No findings notification rules in state. Nothing to migrate.\n'
  exit 0
fi

# ---------------------------------------------------------------- read rules

headers="$tmpdir/headers"
printf 'DD-API-KEY: %s\nDD-APPLICATION-KEY: %s\n' "$DD_API_KEY" "$DD_APP_KEY" \
  >"$headers"

url_prefix="https://api.$site"
url="$url_prefix/api/v2/security/findings/notification_rules?page%5Bsize%5D=1000"
page=0

fetch_page() {
  curl -q --silent --show-error --fail --max-time 30 \
    --retry 3 --retry-delay 2 \
    -H @"$headers" "$1" >"$tmpdir/api.$page.json" \
    || die "API request failed"
}

fetch_page "$url"
page=1
while :; do
  next=$(jq -r '.links.next // empty' "$tmpdir/api.$((page - 1)).json")
  [ -z "$next" ] && break
  case "$next" in
    "$url_prefix"/*) ;;
    /api/v2/security/findings/notification_rules*) next="$url_prefix$next" ;;
    *) die "API returned a link outside $url_prefix, refusing to follow it" ;;
  esac
  [ "$page" -ge 100 ] && die "too many pages from the API"
  fetch_page "$next"
  page=$((page + 1))
done

rm -f "$headers"

jq -s 'reduce .[] as $p ({"data": []}; .data += $p.data)' "$tmpdir"/api.*.json \
  >"$tmpdir/api.json" || die "internal error: merging API pages"

# -------------------------------------------------------------------- render

cat >"$tmpdir/render.jq" <<'JQEOF'
def hcl_str: @json | gsub("\\$\\{"; "$${") | gsub("%\\{"; "%%{")
  | gsub("(?<!\\\\)\\\\b"; "\\\\u0008") | gsub("(?<!\\\\)\\\\f"; "\\\\u000C");
def strip_keys: gsub("\\[[^]]*\\]"; "");
def arr_str: if . == null then "null" else "[" + (map(hcl_str) | join(", ")) + "]" end;
def opt_str: if . == null then "null" else hcl_str end;
def addr_key: if . == null then "" elif test("^\\[\\d+\\]$") then "[\"" + .[1:-1] + "\"]" else . end;
def label_prefix: sub("^module\\."; "") | gsub("[^a-zA-Z0-9_-]+"; "_") | ltrimstr("_") | rtrimstr("_");

($api[0].data | map({(.id): .attributes}) | add // {}) as $rules |
($module_map | keys) as $mapped |

[ $state[0] | .. | objects
  | select(.type? == "datadog_security_notification_rule")
  | { addr: .address,
      id: .values.id,
      trig: (.values.selectors?.trigger_source? // "") } ] as $legacy |

[ $legacy[] | select(.trig == "security_findings")
  | .addr as $addr
  | ($addr | capture("^(?<mod>module\\..*\\.)?datadog_security_notification_rule\\.(?<label>[^\\[]+)(?<key>\\[[^]]*\\])?$")) as $c
  | { addr: $addr,
      mod: ($c.mod // ""),
      mod_base: (($c.mod // "") | strip_keys | rtrimstr(".")),
      label: $c.label,
      key: ($c.key // null),
      id: .id }
] as $raw |

[ $raw[] | . + { body: ($rules[.id] // null) } ] as $ins |

([ $ins[] | .id ] | group_by(.) | map(select(length > 1) | .[0])) as $dup_ids |

([ $ins[] | select(.label | test("^[\\p{L}_][\\p{L}\\p{N}_-]*$") | not) | .addr ] | unique) as $bad_labels |

([ $legacy[] | select(.trig != "security_findings") | (.addr | strip_keys) ] | unique) as $sig_bases |

([ $ins[] | select((.addr | strip_keys) as $b | ($sig_bases | index($b)) != null) | .addr ] | unique) as $mixed |

([ $state[0] | .. | objects
   | select(.type? == "datadog_security_findings_notification_rule")
   | (.address | strip_keys) ] | unique) as $existing_new |

( if $saw_module == 1 then
    [ $ins[] | select(.mod != "" and (.mod_base | IN($mapped[]) | not)) | .mod_base ] | unique
  else [] end
) as $unmapped |

[ $ins[]
  | . + { in_place: (.mod != "" and (.mod_base | IN($mapped[]))) }
  | . + { dest_label: (if .in_place then .label
                       else (if .mod == "" then .label
                             else ((.mod | label_prefix) + "_" + .label)
                             end) end) }
  | . + { import_to: (if .in_place
                       then .mod + "datadog_security_findings_notification_rule." + .label + (.key | addr_key)
                       else "datadog_security_findings_notification_rule." + .dest_label + (.key | addr_key) end) }
] as $recs |

($recs | sort_by(.addr) | group_by(.addr | strip_keys)
  | map({ base: (.[0].addr | strip_keys), instances: . })) as $removed_units |

([ $recs[] | select(.in_place and (.mod | test("\\["))) | .mod_base ] | unique) as $keyed_mapped |

([ $recs[] | (.mod + "\u0000" + .label) ]
  | group_by(.)
  | map(select(length > 1) | (.[0] | split("\u0000") | .[0]))
  | unique) as $dup_cfg_groups |

($recs | sort_by(.addr) | group_by(.mod + "\u0000" + .label)) as $groups |

[ $groups[]
  | .[0] as $g
  | { dir: (if $g.in_place then $module_map[$g.mod_base] else "ROOT" end),
      in_place: $g.in_place,
      mod: $g.mod,
      mod_base: $g.mod_base,
      label: $g.label,
      dest_label: $g.dest_label,
      locals_name: ("migrated_findings_" + $g.dest_label),
      removed_base: ($g.addr | strip_keys),
      keyed: any(.[]; .key != null),
      instances: . }
] as $res |

([ $res[] | (.dir + "\u0000" + .dest_label) ]
  | group_by(.)
  | map(select(length > 1) | (.[0] | split("\u0000") | .[1]))
  | unique) as $dup_labels |

([ $recs[] | select((.import_to | strip_keys) as $b | ($existing_new | index($b)) != null) | .import_to ] | unique) as $existing_hits |

([ $ins[] | select(.body == null) | .addr ] | unique) as $missing |

# ---------------------------------------------------------------- errors

( $bad_labels
  | map("resource name in state is not a valid Terraform identifier: " + .)
) as $e_bad_labels |

( $missing
  | map("rule in state missing from the API: " + .)
) as $e_missing |

( $unmapped
  | map("module not mapped: " + . + ". Map it with --module ADDRESS=DIR")
) as $e_unmapped |

( $mixed
  | map("resource mixes findings and signal rules, migrate it manually: " + .)
) as $e_mixed |

( $dup_ids
  | map("the same rule is declared in two resources, state is inconsistent: " + .)
) as $e_dup_ids |

( $keyed_mapped
  | map("module " + . + " is instantiated with count or for_each, it cannot be migrated in place. Do not map it: its rules go to the root module.")
) as $e_keyed_mapped |

( $dup_labels
  | map("cannot derive a unique resource name for: " + .)
) as $e_dup_labels |

( $existing_hits
  | map("a datadog_security_findings_notification_rule already exists in this workspace: " + .)
) as $e_existing |

($e_bad_labels + $e_missing + $e_unmapped + $e_mixed + $e_dup_ids + $e_keyed_mapped + $e_dup_labels + $e_existing) as $errors |

( [$legacy[] | select(.trig != "" and .trig != "security_findings")] | length > 0 ) as $has_signals |

if ($errors | length) > 0 then
  { errors: $errors,
    rules: ($ins | length),
    has_signals: $has_signals,
    root_migration: null,
    root_config: null,
    module_files: [] }
else

  def removed_block($u):
    "removed {\n  from = \($u.base)\n\n  lifecycle {\n    destroy = false\n  }\n}"
    + ([ $u.instances[]
         | "\n\nimport {\n  to = \(.import_to)\n  id = \(.id | hcl_str)\n}"
       ] | join(""));

  def entry($i):
    "    \($i.key | capture("^\\[(?<k>[^]]*)\\]$").k | fromjson | tostring | hcl_str) = {\n"
    + "      name          = \($i.body.name | hcl_str)\n"
    + "      enabled       = \($i.body.enabled | hcl_str)\n"
    + "      finding_types = \($i.body.rule.finding_types | arr_str)\n"
    + "      query         = \($i.body.rule.query | hcl_str)\n"
    + "      window        = \($i.body.aggregation.window | hcl_str)\n"
    + "      mode          = \($i.body.routing.mode | hcl_str)\n"
    + "      targets       = \($i.body.routing.targets | arr_str)\n"
    + "      fallback      = \($i.body.routing.fallback | opt_str)\n"
    + "    }";

  def locals_block($g):
    "locals {\n  \($g.locals_name) = {\n"
    + ([ $g.instances[] | entry(.) ] | join(",\n"))
    + "\n  }\n}";

  def keyed_resource($g):
    "resource \"datadog_security_findings_notification_rule\" \"\($g.dest_label)\" {\n"
    + "  for_each = local.\($g.locals_name)\n\n"
    + "  name    = each.value.name\n"
    + "  enabled = each.value.enabled\n\n"
    + "  routing = {\n"
    + "    mode     = each.value.mode\n"
    + "    targets  = each.value.targets\n"
    + "    fallback = each.value.fallback\n"
    + "  }\n\n"
    + "  rule = {\n"
    + "    finding_types = each.value.finding_types\n"
    + "    query         = each.value.query\n"
    + "  }\n\n"
    + "  aggregation = {\n"
    + "    window = each.value.window\n"
    + "  }\n"
    + "}";

  def unkeyed_resource($i; $g):
    "resource \"datadog_security_findings_notification_rule\" \"\($g.dest_label)\" {\n"
    + "  name    = \($i.body.name | hcl_str)\n"
    + "  enabled = \($i.body.enabled | hcl_str)\n\n"
    + "  routing = {\n"
    + "    mode     = \($i.body.routing.mode | hcl_str)\n"
    + "    targets  = \($i.body.routing.targets | arr_str)\n"
    + "    fallback = \($i.body.routing.fallback | opt_str)\n"
    + "  }\n\n"
    + "  rule = {\n"
    + "    finding_types = \($i.body.rule.finding_types | arr_str)\n"
    + "    query         = \($i.body.rule.query | hcl_str)\n"
    + "  }\n\n"
    + "  aggregation = {\n"
    + "    window = \($i.body.aggregation.window | hcl_str)\n"
    + "  }\n"
    + "}";

  def group_config($g):
    ( if $g.keyed then
        (locals_block($g) + "\n\n" + keyed_resource($g))
      else
        unkeyed_resource($g.instances[0]; $g)
      end );

  ( [ $removed_units[] | removed_block(.) ] | join("\n\n") ) as $migration |

  ( [ $res[] | select(.dir == "ROOT") | group_config(.) ]
    | if length == 0 then null else join("\n\n") end ) as $root_config |

  ( [ [ ($res[] | select(.dir != "ROOT") | {dir: .dir, content: group_config(.)}) ]
      | group_by(.dir)
      | .[]
      | { dir: .[0].dir,
          content: ([ .[].content ] | join("\n\n")) }
    ] ) as $module_files |

  { errors: [],
    rules: ($ins | length),
    has_signals: $has_signals,
    root_migration: $migration,
    root_config: $root_config,
    module_files: $module_files }

end
JQEOF

jq -rn \
  --slurpfile api "$tmpdir/api.json" \
  --slurpfile state "$tmpdir/state.json" \
  --argjson module_map "$module_map" \
  --argjson saw_module "$saw_module" \
  -f "$tmpdir/render.jq" >"$tmpdir/plan.json" \
  || die "rendering failed: the state contains resource addresses this script cannot parse"

if [ "$(jq '.errors | length' "$tmpdir/plan.json")" -gt 0 ]; then
  jq -r '.errors[]' "$tmpdir/plan.json" >&2
  die "cannot generate the migration"
fi

# ------------------------------------------------------------------- output

root_migration=$(jq -r '.root_migration' "$tmpdir/plan.json")
root_config=$(jq -r 'if .root_config == null then "" else .root_config end' "$tmpdir/plan.json")
has_signals=$(jq '.has_signals' "$tmpdir/plan.json")

# Collect every file to write, check all of them before writing any.
paths=()
contents=()

paths+=("findings-migration.tf")
contents+=("$root_migration")

if [ -n "$root_config" ]; then
  paths+=("findings-notification-rules.tf")
  contents+=("$root_config")
fi

module_count=$(jq '.module_files | length' "$tmpdir/plan.json")
i=0
while [ $i -lt "$module_count" ]; do
  mdir=$(jq -r ".module_files[$i].dir" "$tmpdir/plan.json")
  mcontent=$(jq -r ".module_files[$i].content" "$tmpdir/plan.json")
  paths+=("$mdir/findings-notification-rules.tf")
  contents+=("$mcontent")
  i=$((i + 1))
done

conflicts=""
i=0
while [ $i -lt ${#paths[@]} ]; do
  if [ -e "${paths[$i]}" ] || [ -L "${paths[$i]}" ]; then
    conflicts="${conflicts}  ${paths[$i]}$nl"
  fi
  i=$((i + 1))
done

if [ -n "$conflicts" ]; then
  printf '%s: error: refusing to overwrite:\n%s' "$PROG" "$conflicts" >&2
  printf 'Delete the files above and run this script again: it recreates them.\n' >&2
  exit 1
fi

i=0
while [ $i -lt ${#paths[@]} ]; do
  printf '%s\n' "${contents[$i]}" >"${paths[$i]}" \
    || { printf 'delete the files this run created and run it again:\n' >&2;
        j=0; while [ $j -lt $i ]; do printf '  %s\n' "${paths[$j]}" >&2; j=$((j + 1)); done;
        die "cannot write: ${paths[$i]}"; }
  i=$((i + 1))
done

# ------------------------------------------------------------------ summary

rules=$(jq '.rules' "$tmpdir/plan.json")

printf 'Migrated %s findings notification rule(s). Signal rules are not migrated.\n\n' "$rules"
if [ "$has_signals" = "true" ]; then
  printf 'This workspace also has signal rules. Their resource blocks must stay in the config.\n\n'
fi

printf 'Created:\n'
i=0
while [ $i -lt ${#paths[@]} ]; do
  case "${paths[$i]}" in
    findings-migration.tf) note="removed/import blocks, delete after apply" ;;
    *) note="the new rules, keep" ;;
  esac
  printf '  %s   %s\n' "${paths[$i]}" "$note"
  i=$((i + 1))
done

printf '\nNext:\n'
printf '  1. Remove only the migrated findings rules blocks from the config.\n'
printf '  2. terraform plan  (expect imports only, nothing destroyed)\n'
printf '  3. terraform apply\n'
printf '  4. Delete findings-migration.tf\n'
