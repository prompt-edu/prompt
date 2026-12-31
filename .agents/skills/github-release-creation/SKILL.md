---
name: github-release-creation
description: Propose the next version and create a GitHub release for the PROMPT 2.0 repository. Use this when asked to create, draft, or publish a GitHub release.
---

Follow these steps strictly to create a GitHub release for the PROMPT 2.0 repository.

## Step 1 — Propose the version number

Find the last release (`LAST_TAG`) and the time of its commit (`TAG_DATE`):

```bash
gh release view --repo prompt-edu/prompt --json tagName --jq .tagName
git fetch origin main --tags
git log -1 --format=%cI LAST_TAG
```

List the commits since then. The first `git log` shows the ones with a type, sorted by type, the second one the rest:

```bash
TYPED='^(feat|fix|docs|style|refactor|perf|test|build|ci|chore|revert)(\([^)]*\))?!?: '
git log LAST_TAG..origin/main --format=%s | grep -E "$TYPED" | sort
git log LAST_TAG..origin/main --format=%s | grep -vE "$TYPED"
```

Get the PR details:

```bash
gh pr list --repo prompt-edu/prompt --state merged --base main --limit 200 \
  --search "merged:>=TAG_DATE" --json number,title,author,url,body \
  --jq '.[] | {number, title, url, author: .author.login, bot: .author.is_bot,
    breaking: (.body | test("(?mi)^\\W*BREAKING[ -]CHANGE"))}'
```

The git log decides which PRs belong to the release. The PR search can also return the last PR of the previous
release, so ignore every PR whose number is not in the log.

The biggest change since the last tag decides the next version:

| Commits since the last tag | Next version |
|---|---|
| At least one breaking change | major |
| At least one `feat` | minor |
| Anything else | patch |

- **Breaking changes:** look for a `!` in the title and for PRs with `breaking: true`. Squash merges leave the commit body
  empty, so a `BREAKING CHANGE` footer only exists in the PR description, not in the git log. Read the PR to confirm it.
  Ignore the flag on bot PRs: they quote the release notes of the dependency.
- **Commits without a type** were merged before the switch to Conventional Commits (`` `Core`: ... ``, `Interview: ...`).
  Never skip them. `Dependencies` and version bumps count as patch. For every other one, read the title, and the PR
  description if the title is not clear, and judge whether it is a `feat`, a `fix`, another type or a breaking change.
- **Only other types** (`docs`, `chore`, `ci`, ...): propose a patch, and tell the user that the release has no feature or
  fix, so it may not be needed yet.
- **Reverts:** if a commit and its `revert` are both in the list, count neither.

Show the reasoning: the number of commits per type, every breaking change, and a table of the commits without a type with
your judgment and a short reason. Mark the ones you are not sure about.

**Ask the user to confirm:**
> Since **{LAST_TAG}** there are {counts, e.g. 3 `feat`, 7 `fix`}, so I propose **v{version}** ({major, minor or patch}).
> 1. Is this the correct version, and do you agree with my judgment of the commits without a type?
> 2. Are there other breaking changes (e.g. changed environment variables, removed APIs, required migration steps)?

Wait for confirmation before continuing. If an answer changes the size, propose the version again. If the user provides a
different version, use that one.

## Step 2 — Open the version bump PR

Skip this step if all client `package.json` files on `origin/main` already have the confirmed version.

1. Create the branch `chore/bump-version-X.Y.Z` from `origin/main`.
2. Set `"version"` in `clients/package.json` and in every `clients/*/package.json`. Change nothing else; `clients/yarn.lock`
   does not contain these versions. Check the result with `grep '"version"' clients/package.json clients/*/package.json`.
3. Commit the change. The `open-pr` skill pushes only what is committed.
4. Open the PR with the `open-pr` skill, titled `chore(deployment): bump client versions to X.Y.Z`.

Wait until the PR is merged. Do not merge it yourself.

## Step 3 — Collect context

Run the commands from Step 1 again, because other PRs may have been merged in the meantime. If a new commit changes the
proposed version, tell the user and ask how to continue. If the user confirms a different version, go back to Step 2 with
it, so that the client versions match the release, and then repeat this step.

Exclude dependency-only PRs (Renovate / Dependabot) from the main sections — group them separately under **Dependency Updates**.
Also exclude version bump PRs (e.g. "bump client versions to X.Y.Z") from the main change sections.

## Step 4 — Ask for custom additions

Ask the user: Are there any custom items, highlights, or context you would like to add to the release notes?

Wait for the answer before drafting the release body.

## Step 5 — Draft the release body

Compose the release notes using the following structure. Use clear, friendly language — write for a mixed audience of developers, instructors, and students.

```markdown
## Summary

{2–4 sentences describing the main themes of this release. Highlight the most impactful changes for users and developers. Keep it high-level and welcoming.}

{If there are breaking changes, add a clearly visible warning block here. List every one found in Step 1 and every one the user added:}
> [!WARNING]
> **Breaking Changes**
> {List each breaking change on its own line with a brief explanation and any migration steps.}

---

## What's New

### 🎓 Student Facing
{Changes that directly affect the student experience — application submission, certificate pages, self team allocation, student-visible course phases, etc.}
- PR title summary ([#NNN](PR_URL)) by @author

### 👩‍🏫 Instructor Facing
{Changes for course instructors and editors — interview management, team allocation & matching, assessment, presentation, infrastructure setup, intro course, course phase configuration, etc.}
- PR title summary ([#NNN](PR_URL)) by @author

### 🔧 Admin Facing
{Changes for platform admins — core system, authentication, multi-tenancy, AI, security, deployment, infrastructure.}
- PR title summary ([#NNN](PR_URL)) by @author

### 🛠️ Development & Internal
{Developer-facing changes — new APIs, database migrations, testing improvements, seed data, agent setup, documentation, performance, refactoring, build tooling, CI/CD.}
- PR title summary ([#NNN](PR_URL)) by @author

---

## Dependency Updates
{List all Renovate/Dependabot dependency PRs, condensed.}
- Dependency description ([#NNN](PR_URL))

---

**Full Changelog**: https://github.com/prompt-edu/prompt/compare/LAST_TAG...NEW_TAG
```

### Categorisation guide

PR titles follow Conventional Commits, `type(scope)!: subject` (e.g. `fix(team-allocation): ...`). The scope names the area
and decides the section. `docs/contributor/guide/pull_requests.md` has a table that says what each scope covers. Older PRs
carry a backticked or plain tag instead (`` `Application`: ... ``, `Interview: ...`): sort them by the former tag.

| Section | Scopes | Former tags |
|---|---|---|
| Student Facing | `application`, `certificate`, `self-team-allocation` | `Application`, `Certificate`, `Self Team Allocation` |
| Instructor Facing | `interview`, `team-allocation`, `matching`, `assessment`, `presentation`, `infrastructure-setup`, `intro-course`, `templating`, `course-phases` | `Interview`, `Team Allocation`, `Matching`, `Assessment`, `Presentation`, `Infrastructure Setup`, `Intro Course`, `Templating`, `New Phase`, `Course Phases` |
| Admin Facing | `core`, `auth`, `ai`, `security`, `deployment`, `infrastructure` | `Core`, `Authentication`, `Audit Log`, `Security`, `Deployment`, `Infrastructure` |
| Development & Internal | `api`, `database`, `module-federation`, `ui`, `e2e`, `seed`, `agents`, `example` | `General`, `Database`, `API`, `Testing`, `Documentation`, `Docs`, `CI`, `Module Federation`, `Performance`, `UI/UX`, `Seeding`, `Example` |
| Dependency Updates | `deps` | `Dependencies` |

A PR without a scope goes by its type: `docs`, `style`, `refactor`, `perf`, `test`, `build`, `ci` and `chore` go to
Development & Internal. A scope-less `feat`, `fix` or `revert` goes where its content fits best.

If a PR scope or tag is ambiguous or missing, use your judgement based on the PR title and content.
Omit any section that has no entries.

If custom additions were provided by the user, incorporate them naturally into the relevant section or add a highlighted callout in the Summary.

## Step 6 — User approval

Present the full draft release body to the user and ask:
> Does this release text look good? Please confirm to publish, suggest edits, or ask me to change anything before I create the draft release.

Do **not** run `gh release create` until the user explicitly approves.

## Step 7 — Create the draft release

Once the user approves, run:

```bash
gh release create NEW_TAG \
  --repo prompt-edu/prompt \
  --title "NEW_TAG" \
  --notes "APPROVED_BODY" \
  --draft \
  --target main
```

- Always use `--draft` so the user can review on GitHub before publishing.
- Always use `--target main`.
- Replace `NEW_TAG` with the confirmed version tag (e.g. `v2.9.0`).

After the command succeeds, confirm the draft release URL to the user. A maintainer reviews the draft and publishes it as
Latest. Publishing creates the tag on the current `main` and starts the production deployment (`prod.yml`), so every PR merged
before that is part of the release. Tell the user not to publish if PRs were merged after the commits were last listed.
Repeat Step 3 first, then update the notes of the draft, and its tag and title if the version changed.
