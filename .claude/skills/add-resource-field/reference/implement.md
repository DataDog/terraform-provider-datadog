# Phase 4: Branch, client bump, build

## Contents
- Branch
- Client bump
- Build loop

## Branch

First save `git status --short`: it records the user's own uncommitted work, which this run
must never commit, restore or overwrite. If it isn't empty, the user answered how to handle it
at checkpoint 2; if it changed since, ask again.

Then run `git fetch origin` and
`git switch -c <git-user>/<resource>-<field> --no-track origin/master`, unless the user chose
to reuse the current branch. `--no-track` keeps the branch from tracking `master`, so a later
push can't target it.

## Client bump

Only if `go doc` failed. Pin the **earliest client commit that adds the field's setter**, not
`master`: `master` can be months ahead and break unrelated resources.

1. Run `make build`. If it already fails, the local environment is broken: report it before
   bumping.
2. List the commits that touched the model file (newest first) and pick the oldest one that is
   ahead of the pin. Messages are usually "Regenerate client …", so don't rely on them.
   `<snake_case_type>` is the type holding the field; use `datadogV1` for v1.

```bash
gh api "repos/DataDog/datadog-api-client-go/commits?path=api/datadogV2/model_<snake_case_type>.go&per_page=30" \
  --jq '.[] | "\(.sha[0:12]) \(.commit.committer.date[0:10]) \(.commit.message | split("\n")[0])"'
gh api "repos/DataDog/datadog-api-client-go/compare/<pinned>...<sha>" --jq '.status, .ahead_by'  # must be "ahead"
go get github.com/DataDog/datadog-api-client-go/v2@<sha>
go mod tidy
go doc github.com/DataDog/datadog-api-client-go/v2/api/datadogV2.<Type>.Set<PascalField>
make build
```

- `go doc` still fails: try the next newer commit. No commit has the field: the client hasn't
  been regenerated yet, so report it and stop.
- `make build` fails before any field code exists: the bump broke something unrelated, so
  report the errors and stop.
- Re-download the spec at the new commit, so field shapes match the client.

## Build loop

Run `make fmt`, `make docs` and `make build`. If one fails, fix it and run it again. Then:

- Restore each file `make fmt` changed that's outside this change and wasn't in the saved
  status (`git checkout HEAD -- <file>`). It routinely rewrites unrelated files. Never restore
  a file that was in the saved status: that discards the user's work.
- Check that `docs/resources/<name>.md` shows the new attribute. If it doesn't, either a
  Description is missing, the attribute isn't wired into the schema, or the doc is listed in
  `exclude_files` in `scripts/generate-docs.sh`.

**Excluded doc.** The generator rewrites every doc, so:
1. If the saved status lists files under `docs/`, ask the user first.
2. Run `make docs` (it refuses to run while an excluded doc has uncommitted changes) and save
   `git status --porcelain docs/`: those are this change's docs.
3. Run `go tool tfplugindocs generate --provider-name datadog --rendered-provider-name "terraform-provider-datadog"`
   and save `git diff docs/resources/<name>.md` to a temp file.
4. Undo every other doc it changed that isn't in the saved list (`git checkout HEAD -- <file>`
   for modified or deleted files, `rm` for new ones), restore the excluded doc the same way,
   and re-apply only the new attribute's hunks from the saved diff by hand.
