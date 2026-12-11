# Evals for add-resource-field

`evals.json` is the regression set for this skill: re-run it after changing the skill. It is
not a log of every backtest, so keep it small: about 5–8 cases, one per distinct shape or
edge case. Each case's `covers` field says what it uniquely tests.

## Adding a case

Run backtests freely. Fix the skill from what they find, then add the case here only if:

- it failed in a way no existing case covers, or
- it covers an existing case's shape better (then **replace** that case instead of adding one).

Two cases with the same shape (two simple scalars, two oneOf variants) are one case too many.

Prefer cases that came from real backtests over cases written from reading a diff. Keep
`covers` to one phrase naming the shape, and keep backtest history out of this folder.

## Checks for every case

Score these on every case, on top of its own `expected_behavior`:

- Asks only at the checkpoints, and waits for answers before editing.
- Doesn't change how existing attributes are sent; existing cassettes still replay, including
  other tests that create the resource (data source tests, for example).
- Reverts unrelated `make fmt` changes.
- Never claims "verified" without a recorded cassette that replays green.

A behavior belongs in a case only if Claude without this skill would likely get it wrong.
Generic checks ("make build passes", "finds the field") don't measure the skill.

## Shape coverage

| Shape | Case |
|---|---|
| Plugin Framework, oneOf variant, client bump, excluded doc | reroute_to_team |
| SDKv2, oneOf variant with discriminator, mirrored data source and example | downtime duration policies |
| Two implementations (SDKv2 + Plugin Framework), bump for a field on an existing type | critical_query |
| Read-only "what is missing?", fixed report format | datadog_service_level_objective |
| Plugin Framework create-time flag (no replace) | create_default_retention_filters |
| Plugin Framework nested scalar, sibling schema defaults vs cassettes | collect_service_quotas |
| Broad request, field only on master spec, loosened sibling constraint, cassette scrubbing | notification rule bundle_config.enabled |
| Enum with feature flag | gap |

## Running a case

1. In a fresh session and a throwaway worktree, run the case's `setup`. Copy the skill in if it
   isn't committed.
2. Give the session the `query`. It must not look at the `reference_solution` commit or later
   history.
3. Score each `expected_behavior` as pass or fail, then compare the diff with
   `git show <reference_solution>`.
4. Fix the skill and re-run the failing case. Delete the worktree afterwards.
