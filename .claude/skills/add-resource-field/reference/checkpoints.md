# Phase 3: Report and checkpoints

## Contents
- Missing-fields report
- Checkpoint 1: which fields
- Checkpoint 2: shape and decisions
- Shape preview

After Phase 1 (which resource, or which implementation is registered), ask the user
questions only at these two checkpoints and at the PR approval. Skip any question the request
already answers.

## Missing-fields report

ALWAYS use this structure, with one table per group. Leave out empty groups and name them
in one line.

```markdown
Spec: <v1|v2> at client <commit>. Resource: datadog_<name> (<Plugin Framework | SDKv2 | both>).

### <Group>
| Field | Spec type and flags | Where | In pinned client | Evidence |
|---|---|---|---|---|

Not offered: <field> — <reason>

Changes to existing fields (bump only): <field>: <pinned flags> → <new flags>
```

- **Where**: the schema path (`metrics_config.collect_x`, `variant <OneOfVariantSchema>`), or
  the response schema for response-only fields. List every place a shared schema appears.
- **In pinned client**: yes, or no (needs a client bump), from `go doc`.
- **Evidence**: the script line, plus the grep that confirmed a MISSING mark. Keep it short.
- **Not offered**: only fields no group covers, such as a field the code deliberately leaves
  out (a comment saying the API doesn't support it). Groups 5 and 6 already say they're not
  offered.

Groups, in this order:

1. **Missing request fields**: settable fields the resource doesn't expose.
2. **Missing variants**: new `oneOf` alternatives, with their fields.
3. **Response-only**: fields that would be Computed only, including relationship ids
   (`relationships.created_by`).
4. **Needs config or calls the provider doesn't make**: the spec ties the field to settings
   the resource doesn't have, or the API returns it only with a read parameter the resource
   doesn't send.
5. **Renamed or flattened**: marked MISSING by the script, but already exposed under another
   name. Say which attribute covers it. Not offered.
6. **Deprecated**: not offered unless the user asks.

If the user asked only which fields are missing, stop after the report. Otherwise show the
report and checkpoint 1 in the same message.

## Checkpoint 1: which fields

One multi-select question listing the rows of groups 1 to 4. If they don't fit, merge
related rows (a variant and its fields) or ask several questions.

- **Fields named in the request**: pre-select them, plus anything their change depends on (a
  variant's discriminator value, a parent object). If the report found no other request
  fields or variants (groups 1, 2 and 4; ignore response-only rows), skip the question.
- **Request that names only the resource or a broad area**: pre-select nothing, but say which
  fields you'd add and why.
- **More than about three unrelated fields picked**: suggest one PR per field or feature,
  and ask which to do now.
- **tfgen candidate** (a hand-written v2 resource): add one option to the question: "Onboard
  this resource on tfgen instead". Explain that the API owner annotates the spec
  (`.generator-v2/docs/generating/resources.md`, with `overwrites:` to replace the hand-written
  resource), and tfgen then adds fields like these automatically. If the user picks it, stop
  and point them to that page. Otherwise continue by hand. If checkpoint 1 would be skipped
  because the field was named, ask this as its own question instead.

## Checkpoint 2: shape and decisions

Show one table row per chosen field: field | attribute type | Optional/Computed/default |
validators | removal behavior | client bump. Fill it with the recommended shape, and mark the
cells a question below can change. Add a shape preview (below) when it applies.

Then ask, in one batch, only the questions the chosen fields raise:

| Raised by | Question | Options |
|---|---|---|
| Always | Record cassettes against the Frog org now? Recording creates and deletes objects in the test org and needs `dd-auth`. | Record now (recommended: it verifies the field against the API and allows a schema default) / Record later (the PR opens as a draft and says cassettes aren't recorded) |
| Current branch isn't `master` | Reuse this branch? | Reuse / New branch from `master` |
| `git status --short` isn't empty | These files have uncommitted changes (list them). They won't be committed. How should the branch be made? | You commit or stash them first / Reuse the current branch / Carry them onto the new branch uncommitted |
| Sibling attributes use a schema default, the field is in the response, and the user chose "Record later" | Skip the default? Mirroring it changes every request, so every existing cassette must be re-recorded, which needs recording. | No default: Optional + Computed, explained in the PR / Switch to "Record now" and mirror the default |
| The spec requires the field in the request | Make it Required? That breaks existing configs. | Optional, checked in validation / Required |
| Only in the create schema, and the description doesn't say whether later changes matter | Should changing it replace the resource? | No: a create-time instruction / Yes: `RequiresReplace` |
| Not in the pinned client | Bump `datadog-api-client-go` to the earliest commit that has the field (Phase 4 finds it)? | Bump / Stop |
| Group 4 | Add it anyway? The tests may not be recordable until the provider supports the required config. | Add it, noted in the PR / Skip it |

With "Record now" and a sibling schema default, mirror the default without asking. Ask the
recording question first if your question tool can't show a follow-up in the same batch.

Use the answers in later phases. Don't ask the same question again.

## Shape preview

Show how a user would write the new attribute, in HCL, when any of these apply:

- it's nested, or a new `oneOf` variant;
- its Terraform name differs from the API or client name (renamed, singular block for a
  plural array, flattened wrapper);
- it goes inside an existing block or nested object.

Use the Terraform names and keep it to the path from the resource down, 5 to 15 lines, with
`# new` on added lines. Skip it for a plain top-level scalar: the table row is enough.

```hcl
resource "datadog_<name>" "example" {
  rule {
    action {
      new_variant {                      # new: variant <OneOfVariantSchema>
        target_id = "<uuid>"             # new: required when the block is set
      }
    }
  }
}
```
