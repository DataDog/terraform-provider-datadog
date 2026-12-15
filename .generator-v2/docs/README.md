---
ddoc:
  confluence_id: "6733104627"
  confluence_space: "API"
  confluence_parent: "4784881958"
---

# Datadog's Terraform provider generator

tfgen turns tag-scoped Terraform family declarations into provider code.
Each artifact block in `x-datadog-tf-generator` becomes a generated resource or data
source, registered in the provider and shipped like any other.

**Lets get started.**

| You are… | Go to | What you get |
|---|---|---|
| An API owner who wants a Terraform artifact for your endpoint | [generating/](generating/README.md) | How to annotate, and what reaches you afterwards |
| A maintainer holding a generated pull request | [shipping/](shipping/README.md) | What to finish, test, and check before merge |
| Looking at a failed or surprising run | [reference/diagnostics.md](reference/diagnostics.md) | Report statuses, diagnostics, what each failure means |
| Changing tfgen itself | [internals/](internals/README.md) | Architecture, the stages, and where to add a shape |

**The two pages worth keeping in mind:**

- [reference/scope.md](reference/scope.md): what tfgen can do today. If you are
  wondering whether something is supported, this is the page to read.
- [reference/annotation.md](reference/annotation.md): every accepted annotation
  field, generated from the schema the generator validates against.

## How it works

```
OpenAPI tag (datadog-api-spec)
  │  declares x-datadog-tf-generator families and their operation groups
  ▼
openapi-transformer ─── validates the annotation, carries it into the compiled spec
  │
  ▼
tfgen generate ──────── parse → model → bind to the Go SDK → emit
  │
  ▼
generated provider code + example + acceptance-test scaffold (currently disabled via --emit-tests) + run report
  │
  ▼
a human finishes the test, records a cassette, reviews, merges
```

## Reference

| Page | What it is |
|---|---|
| [reference/scope.md](reference/scope.md) | What is supported, what is not |
| [reference/annotation.md](reference/annotation.md) | `x-datadog-tf-generator` fields  \[generated\] |
| [reference/cli.md](reference/cli.md) | `tfgen` commands and flags \[generated\] |
| [reference/diagnostics.md](reference/diagnostics.md) | Reading a failed run |
| [pipeline.md](pipeline.md) | What triggers generation, and who owns it |
| [decisions/](decisions/) | Why things are the way they are |

## House rules for these docs

These exist because this documentation set drifted badly once: an annotation field
was documented for seven weeks after it failed to merge, the stated scope was wrong
on seven pages at once, and half a page described a workflow that had been deleted.
Each rule below is a direct response to one of those.

1. **One scope file.** Only [reference/scope.md](reference/scope.md) states what
   is supported. Everything else links to it.
2. **Tables of flags, fields, statuses, or codes are generated.** If it cannot be
   derived from a source of truth, do not tabulate it; write a sentence instead.
   See `cmd/tfgen-docs`.
3. **Never re-document another repository's workflow.** Name the owner, link, stop.
4. **Links point at paths on the default branch.** Never a commit permalink, never a
   branch. Citing branch state as shipped state is what made an unmerged feature
   look real.
5. **Unmerged work gets a [decision record](decisions/), not a reference page.**
   Reference describes what runs today.
6. **Every page names its reader in the first sentence.** It is also the cheapest
   test of whether the page belongs where it sits.
7. **Working notes do not live here.** Not as a peer of a reference page.

Generated pages carry a `DO NOT EDIT` header. Regenerate with:

```sh
make tfgen-docs        # rewrite them
make tfgen-docs-check  # fail if any is stale (exit 3)
```

## Mirroring to Confluence

These files are the source of truth for the Confluence docs in the `API` space. ddoc
has no repository-level config; it is configured per file, in the leading YAML block
each page carries.

The mapping is deliberately simple:

- **`README.md` carries `confluence_id: "6733104627"`** and so replaces the existing
  [Terraform Generator v2](https://datadoghq.atlassian.net/wiki/spaces/API/pages/6733104627)
  page in place. That page stays the entry point and keeps its URL and inbound links.
- **Every other page is new** and carries `confluence_parent: "6733104627"`, so it is
  created under that entry point rather than at the space root.

> **ddoc never deletes a Confluence page.** Removing Markdown leaves its page in
> place, so the superseded pages have to be deleted by hand.

Publishing is automatic: the org-scoped dd-octo-sts policy in `DataDog/.github`
(`ddoc-sync-consumer-read-repos`, `repositories: []`) already authorizes this
repository, and `ddoc-sync-consumer` publishes on every push to the default branch.
So **merging a change to any of these files republishes its page.** Nothing happens on
a feature branch.

```sh
ddoc sync --dry-run .generator-v2/docs
```

The Confluence tree mirrors this directory structure: each directory's `README.md`
is the page its siblings hang under, and `pipeline.md` sits at the top alongside them.

Two ddoc behaviours worth knowing:

- Only a file named exactly **`index.md`** parents its siblings automatically, and
  inheritance is not recursive. `README.md` is not special to ddoc, so each page names
  its parent explicitly in `confluence_parent`. Adding a page means pointing it at its
  directory's index page ID.
- The sync service never writes resolved IDs back to GitHub; only the local CLI does.
  Every page here already records its `confluence_id`, so updates target pages by ID
  rather than resolving them by title. That matters: "Reference" was already taken in
  this space, which is why the reference index is titled "tfgen reference".
