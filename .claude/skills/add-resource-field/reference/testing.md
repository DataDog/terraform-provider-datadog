# Phase 5: Tests and cassettes

## Contents
- Test shape
- Unit tests
- Record and replay
- Troubleshooting

Tests: `datadog/tests/resource_datadog_<name>_test.go`. Cassettes:
`datadog/tests/cassettes/<TestName>.yaml` + `.freeze`, recorded against the Frog org and
replayed offline by CI.

## Test shape

Add new test functions (`TestAcc<Resource>With<Field>_Create` / `_Update`, or whatever naming
the file uses) instead of changing existing ones. Changing an existing test's config forces you
to re-record its cassette. Exception: if every config now sends the field (a schema default),
add assertions to the existing tests and re-record them.

Steps to cover:
1. Set on create.
2. Change on update.
3. Remove from config, then assert the chosen removal behavior (value kept, or
   `TestCheckNoResourceAttr`). If removing it is a validation error (a discriminator value
   requires it), skip this step and cover the error in a unit test.
4. Omitted on create, if the result isn't obvious.
5. Import, if the file's tests have an import step, with `ImportStateVerifyIgnore` for fields
   the API doesn't return.

Pass the attribute's HCL as a format argument to the config function, so the steps differ by
one line. Copy the provider setup and `CheckDestroy` from the file's existing tests, and use
`uniqueEntityName(ctx, t)` for names. A new test file needs an entry in
`testFiles2EndpointTags` in `datadog/tests/provider_test.go`.

A resource with two implementations has a separate test file for each. The Plugin Framework
one sets the switch variable with `t.Setenv(...)`. Add tests to both.

Every acceptance test runs through the cassette recorder, even a step that only expects a
plan-time error, so an unrecorded `ExpectError` test fails CI. Test pure validation in unit
tests instead.

## Unit tests

Unit tests cover what cassettes can't. Add them only where they do:

- **Validators you add or change**: always. Configs rejected at plan time never reach the
  API, so no cassette covers them. Test each rejected combination, one accepted combination
  per rule, and unknown values (which must not be validated).
- **Request builder and state updater**: only for a case no recorded step covers. Replay
  compares request bodies exactly and `TestCheckResourceAttr` checks read-back, so a recorded
  step already covers false-vs-null. Add them when cassettes are recorded later, or for a
  branch no valid config reaches.

Plugin Framework validators: build the model, encode it with `tfsdk.State{Schema: …}.Set`,
then pass `tfsdk.Config{Schema: …, Raw: state.Raw}` to each `ConfigValidators(ctx)` entry's
`ValidateResource`, as `datadog/fwprovider/resource_datadog_team_notification_rule_test.go`
does. SDKv2: call the `ValidateFunc`/`ValidateDiagFunc` directly, or `CustomizeDiff` through
`schema.TestResourceDataRaw`.

Files: `datadog/fwprovider/<resource file>_test.go` (Plugin Framework) or
`datadog/<resource file>_unit_test.go` (SDKv2); create it if it doesn't exist. Run with
`make test TESTARGS='-run <TestName>'`: `AGENTS.md` forbids raw `go test`.

## Record and replay

Record or not as the user answered at checkpoint 2.

**If recording:** get Frog credentials and record in **one** Bash command, so the keys stay
in that shell and are never printed or written to the repo. Anchor the pattern so other tests
aren't re-recorded:

```bash
creds="$(dd-auth --domain frog.datadoghq.com --force-app-key --output)" && eval "$creds" \
  && [ -n "$DD_API_KEY" ] && [ -n "$DD_APP_KEY" ] \
  && unset DD_TEST_SITE_URL \
  && export DD_TEST_CLIENT_API_KEY="$DD_API_KEY" DD_TEST_CLIENT_APP_KEY="$DD_APP_KEY" \
  && make testacc RECORD=true TESTARGS='-run ^TestAcc<Resource>With<Field>'
```

Capturing `creds` first stops the chain if `dd-auth` fails. Add `--no-cache` only if cached
keys stop working: it mints a new key pair in Frog every time. Cassettes must come from Frog,
which is why the command unsets `DD_TEST_SITE_URL`.

Run it yourself. If `dd-auth` needs an interactive login, ask the user to run
`! dd-auth --domain frog.datadoghq.com -- true`, which logs in without printing keys, then
run the command again. Never have the user run the `--output` line: it prints the keys.

Then replay, which needs no keys:

```bash
make testacc RECORD=false TESTARGS='-run ^TestAcc<Resource>With<Field>'
```

The repo is public, and responses can contain the recording user's name, email, handle,
avatar and id (in `included`, `created_by` or `author`). Grep the new cassettes for the
user's name and email. If any appear, ask whether to replace them with the shared
`frog@datadoghq.com` user's values from another cassette, in response bodies only, then replay.

**If not recording:** if `grep -n "func skipIfNoCassette" datadog/tests/*.go` finds the
helper, make it the first line of each new acceptance test, before provider setup (setup
writes a `.freeze` file), so CI skips the test instead of failing. If it doesn't exist, don't
add one: the PR says the new tests fail in replay until recorded.

**Either way,** replay the resource's existing tests. A failure here usually means the field
is sent when unset. If a failure changes between runs, rerun that test alone and on the base
commit before blaming your change.

```bash
make testacc RECORD=false TESTARGS='-run ^TestAcc<Resource> -skip ^TestAcc<Resource>With<Field>'
```

Also replay other tests that create the resource, such as data source tests:
`grep -ln '"datadog_<name>"' datadog/tests/*_test.go`. A resource with two implementations
usually has two test-name prefixes; cover both.

`TESTARGS` reaches the shell unquoted: quote patterns with `(` or `|`, and write a `$` anchor
as `$$` for Make. Put single quotes outside, so your own shell doesn't expand `$$` to its
process ID: `TESTARGS='-run "^(TestA|TestB)$$"'`. Check the test count,
since a broken pattern runs 0 tests and still prints DONE.

Delete stray files: an unrecorded test leaves a `.freeze`, and a failed recording leaves a
partial `.yaml` and `.freeze`. Commit each new `.yaml` and `.freeze`. Re-record an existing
cassette only when its request change is intended, and say so in the PR.

## Troubleshooting

| Error | Fix |
|---|---|
| `Provider produced inconsistent result after apply` | The state updater produced a different value from the plan: null vs zero, or the API normalizes the value. |
| `After applying this test step, the plan was not empty` | Perpetual diff. Make the attribute Computed, or fix the null/zero mapping. |
| `provider returned unknown value after apply` | A Computed attribute isn't set on every path of the state updater. |
| Field absent from the recorded request | The request builder isn't wired, or the SDKv2 `GetOk` zero-value trap. |
| Field absent from the recorded response | The API ignores it (feature flag, wrong endpoint). Stop and report. |
| An existing test no longer replays | The new field is sent when unset. Fix the request builder. |
