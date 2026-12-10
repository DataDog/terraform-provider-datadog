---
name: add-resource-field
description: >
  Adds new fields from the Datadog v1/v2 OpenAPI spec to an existing Datadog Terraform
  provider resource and opens a review-ready PR. Covers Plugin Framework (datadog/fwprovider)
  and SDKv2 (datadog/) resources. Finds the fields the resource doesn't expose yet, maps each
  to a Terraform attribute, bumps
  datadog-api-client-go if needed, writes the schema, request builder, state updater and
  acceptance tests, optionally records cassettes against the Frog org, and opens the PR
  with gh. Use when the user wants to add or expose a field, attribute, argument or option
  on an existing datadog_* resource, or asks which API fields a resource is missing.
compatibility: Requires git, gh (authenticated), Go, Python 3 with PyYAML (pip install pyyaml), and network access to github.com for the OpenAPI specs.
---

# Add a field to a Datadog resource

Terms used throughout:
- **field**: a property in the OpenAPI spec.
- **attribute**: its entry in the Terraform schema.
- **request builder**: the function that turns plan or config into the API request.
- **state updater**: the function that copies the API response into state.
- **variant**: one alternative of a `oneOf` in the spec, usually selected by a **discriminator**
  enum such as `<x>_type`.

## Workflow

Copy this checklist into your response and update it as you go:

```
Add-field progress:
- [ ] 1. Inputs: resource, implementation, files, API operations, precedent
- [ ] 2. OpenAPI: missing fields found and verified
- [ ] 3. Checkpoints: report shown, fields picked, shape and decisions answered
- [ ] 4. Implement: client bump (if needed), code, make docs + make build pass
- [ ] 5. Test: tests written and compile; cassettes recorded or explicitly skipped
- [ ] 6. PR: user approved title/body, PR opened, checks reported
```

### 1. Inputs

Ask which resource, unless the user already named it. When you ask, show a complete
request the user can reuse ("Add `<field>` to `datadog_<name>`", or "Which API fields is
`datadog_<name>` missing?"). Then follow
[reference/inputs.md](reference/inputs.md) to find:
- the implementation: Plugin Framework, SDKv2, or both during a migration;
- the files;
- the API version and operationIds;
- the closest precedent PR in `git log`, or the closest existing attribute if there is none;
- data sources and examples that already show that attribute, which get the new one too.

If the resource is generated from FieldSpec entries, stop using this skill and follow
`AGENTS.md`.

### 2. OpenAPI

Follow [reference/openapi.md](reference/openapi.md):
1. Download the spec at the pinned client version. Run `scripts/inspect_fields.py op` on the
   create, update and get operations.
2. Run `scripts/inspect_fields.py fields` to list the MISSING fields, including inside
   `oneOf` variants, and verify each one.
3. Check the pinned Go client with `go doc`.
4. If the spec says a field only works with other config ("only for X monitors", "requires
   Y"), check that the provider can express that config.

### 3. Checkpoints

Follow [reference/checkpoints.md](reference/checkpoints.md):
1. Show the missing-fields report in its fixed format. If the user only asked which fields
   are missing, stop here.
2. **Checkpoint 1:** ask which fields to add.
3. **Checkpoint 2:** work out each chosen field's Terraform shape with
   [reference/type-mapping.md](reference/type-mapping.md). Show the shape table, with an HCL
   preview for nested, oneOf or renamed fields, and ask the decisions those fields raise in
   one batch, including recording and branch. Wait for the answers before editing anything.

### 4. Implement

1. **Branch and client bump:** follow [reference/implement.md](reference/implement.md). Save
   `git status --short` before branching, and bump only if `go doc` failed, to the earliest
   client commit that adds the setter.
2. **Code:** follow [reference/plugin-framework.md](reference/plugin-framework.md) or
   [reference/sdkv2.md](reference/sdkv2.md), with the shape from checkpoint 2. If the resource
   has both implementations, change both with identical behavior. Copy the precedent's diff
   and existing attributes of the same kind in the file. Go through the guide's checklist.
3. **Build loop:** `make fmt`, `make docs` and `make build` until they pass, as
   [reference/implement.md](reference/implement.md) describes.

### 5. Test

Follow [reference/testing.md](reference/testing.md):
1. Write acceptance tests that set, change and remove the attribute, and unit tests only where
   recordings can't cover the case.
2. Compile loop: run `go vet` on `./datadog/tests/` and on each package with new unit tests
   (`make build` doesn't compile `_test.go` files). Fix and repeat until clean, then run
   `make build` again: it checks goimports on the new test files.
3. Record or not, as answered at checkpoint 2. On a failure, use the troubleshooting table,
   fix, and re-run. If the API rejects or ignores the field, stop and report. Never weaken an
   assertion to make a test pass.

### 6. PR

1. Commit. Stage files by name, never `git add -A` or `git add .`, and leave out every file in
   the saved status. The message title is identical to the PR title, and the message ends with
   the attribution lines from the system reminder.
2. Draft the PR with [reference/pr-template.md](reference/pr-template.md).
3. Show the title, body and label (`changelog/feature`) to the user. Push and run
   `gh pr create` only after approval. If cassettes aren't recorded, open it with `--draft`
   unless the user says otherwise. If `gh pr create` fails, report the error and ask.
4. Run `gh pr view --json mergeStateStatus`. If it's `DIRTY`, CI won't run: `git fetch origin`,
   merge `origin/master` (for a `go.mod` conflict, keep the newer client pin), run
   `go mod tidy` and `make build`, and push. Don't force-push.
5. Wait for checks with `gh pr checks --watch`. Stop when only checks that wait for review
   remain, and watch the new head commit after each push. For a failure, run
   `gh run view <id> --log-failed`. Fix failures caused by this change and push. Report
   anything else verbatim.
6. Report the PR URL, fields added, client bump (yes/no), cassette status, what wasn't run
   and why, and what's left.

## Rules

- **Never claim "verified", "working" or "replays green"** unless a cassette for the new
  tests replayed green in this run. Otherwise write: "builds cleanly and tests compile;
  behavior against the API not yet verified."
- **Don't break existing configs.** A new attribute is Optional or Computed. Making one
  Required needs the user's approval. Never change how an existing attribute is sent. Adding
  or changing validation on an existing attribute, tighter or looser, needs the user's
  approval and a PR note.
- **Minimal diff.** Add only the chosen fields. Put unrelated problems you notice in the PR's
  reviewer notes, not in the code.
- **The spec decides the field's shape; the resource file decides the code style.**
- **Fix your own errors, stop on external ones.** Fix build, vet and test failures in the
  change. Stop and report, quoting the error, when the field is missing from the spec or
  client, or when the API rejects it.

## Script

`scripts/inspect_fields.py`: run it, don't read it. `--help` lists the subcommands (`ops`,
`op`, `fields`). Usage and output are shown in [reference/openapi.md](reference/openapi.md).
