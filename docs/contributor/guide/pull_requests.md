---
sidebar_position: 5
---

# Pull Request Structure

Every change reaches `main` through a pull request. A consistent PR structure keeps the review
fast and the release notes readable. This page describes how to title and describe a PR.

## Title

PRs are squash-merged, so the PR title becomes the commit message on `main`. It follows
[Conventional Commits](https://www.conventionalcommits.org/), and the required
`pr-title / conventional-commit` check rejects any other format:

```text
type(scope)!: subject
```

- The **type** is required: `feat`, `fix`, `docs`, `style`, `refactor`, `perf`, `test`, `build`,
  `ci`, `chore` or `revert`.
- The **scope** is optional and names the affected area in lowercase, with hyphens between words.
- The **`!`** is optional and marks a breaking change.
- The **subject** is a short, lowercase summary in the imperative mood (`add`, not `added`)
  suitable for release notes. Do not repeat the scope inside the subject, and do not add emojis.

Examples:

```text
fix(assessment): keep tutor evaluation without deadline from blocking unmark as final
feat(team-allocation): scope tutor access to assigned team
docs: add pull request structure guide
```

The organization-wide [contributing guide](https://github.com/prompt-edu/.github/blob/main/CONTRIBUTING.md#conventional-commits)
describes each type in detail.

### Scopes

Scopes replace the former backticked tags. Use the area that fits best: `core`, `auth`,
`module-federation`, `course-phases`, `application`, `interview`, `team-allocation`,
`self-team-allocation`, `matching`, `assessment`, `certificate`, `intro-course`, `templating`,
`database`, `api`, `ui`, `deps`. Leave the scope out when the change spans several areas or the
type already says it all (for example `docs:` or `ci:`).

## Body

Fill in every section of the [PR template](https://github.com/prompt-edu/prompt/blob/main/.github/pull_request_template.md).
Keep all headings, helper text, and checklist items, and tick the boxes that apply.

| Section                        | What to write                                                              |
| ------------------------------ | -------------------------------------------------------------------------- |
| **What is the change?**        | A brief description of what was changed or added.                          |
| **Reason for the change**      | Why the change was made. Link the related issue (e.g. `Closes #123`).      |
| **How to Test**                | Numbered steps a reviewer can follow to verify the change.                 |
| **Screenshots**                | Before/after images for any visual change.                                 |
| **PR Checklist**               | Tick what is true: tested, clean code, tests updated, screenshots, docs.   |

## Before you open the PR

- `make lint` and `make test` pass.
- Server: protected routes sit under `/api/course_phase/:coursePhaseID` with the correct roles,
  and `db/sqlc/` is regenerated and committed alongside any migration or query change.
- Client: no `any`, and shared libraries are reused over custom code.
- Tests are added or updated for the behavior you changed.
