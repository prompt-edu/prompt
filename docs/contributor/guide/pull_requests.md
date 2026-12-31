---
sidebar_position: 5
---

# Pull Request Structure

Every change reaches `main` through a pull request. A consistent PR structure keeps the review
fast and the release notes readable. This page describes how to title and describe a PR, and how
to title and label an issue.

## Title

PRs are squash-merged, so the PR title becomes the commit message on `main`. The commit holds only
the title and the PR number, which links to the PR. The PR body stays out, since its screenshot
links and checkboxes make the Git log hard to read, and a line starting with `BREAKING CHANGE:`
could trigger release tools by accident.

The title follows [Conventional Commits](https://www.conventionalcommits.org/), and the required
`pr-title / conventional-commit` check rejects any other format:

```text
type(scope)!: subject
```

- The **type** is required: `feat`, `fix`, `docs`, `style`, `refactor`, `perf`, `test`, `build`,
  `ci`, `chore` or `revert`.
- The **scope** is optional and names the affected area. Use one from the [scope table](#scopes).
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

The scope tells readers which part of PROMPT a change affects. The release notes also sort PRs
into sections by scope. Scopes replace the former backticked tags.

- **Pick the most specific scope.** A change inside one phase uses that phase's scope, even when
  it touches the phase's database, API or UI, e.g. `fix(assessment): ...`.
- **Leave the scope out** when the change spans several areas, or when the type already says it
  all: `docs: ...`, `ci: ...`.
- **Use only the scopes below.** They are lowercase, and each has a GitHub label with the same
  name. To add a new one, add it to this table, to the scope list in the `open-pr` skill, and to a
  section in the `github-release-creation` skill, all in the same PR, and create its label. A new
  phase gets its own scope, e.g. `feat(presentation): add the presentation phase`.

| Scope                  | What it covers and when to use it                                                                                                                                                                                                                                    | Example                                                                     |
| ---------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------- |
| `core`                 | The core server and client (`servers/core`, `clients/core`): courses, the course configurator, course copy, students and users, login and roles, mailing, the audit log, organizations and announcements. Use a phase scope when the change is about a single phase. | `feat(core): add course mailing campaigns`                                  |
| `application`          | The application phase: the public application form, reviewing applications and the acceptance and rejection mails. Its code lives in core, but it has its own scope.                                                                                                 | `fix(application): load the form when the user has no email`                |
| `interview`            | The interview phase (`clients/interview_component`, `servers/interview`): interview slots, scheduling and interview scores.                                                                                                                                          | `feat(interview): let students book an interview slot`                      |
| `matching`             | The matching phase (`clients/matching_component`): the export to and import from the matching of students to projects.                                                                                                                                               | `fix(matching): keep the student order in the export`                       |
| `team-allocation`      | The team allocation phase (`clients/team_allocation_component`, `servers/team_allocation`): lecturers assign students to teams, including the TEASE integration. Use `self-team-allocation` when students form the teams.                                            | `feat(team-allocation): show tutors their team`                             |
| `self-team-allocation` | The self team allocation phase (`clients/self_team_allocation_component`, `servers/self_team_allocation`): students create and join their own teams.                                                                                                                 | `fix(self-team-allocation): block joining a full team`                      |
| `assessment`           | The assessment phase (`clients/assessment_component`, `servers/assessment`): competencies, self, peer and tutor evaluations, action items and grades.                                                                                                                | `fix(assessment): add the failing grades 4.3 and 4.7`                       |
| `certificate`          | The certificate phase (`clients/certificate_component`, `servers/certificate`): certificate templates and PDF generation.                                                                                                                                            | `fix(certificate): hide the phase from course editors`                      |
| `presentation`         | The presentation phase (`clients/presentation_component`, `servers/presentation`): presentation slots, materials and instructor feedback.                                                                                                                            | `feat(presentation): let students upload their slides`                      |
| `infrastructure-setup` | The infrastructure setup phase (`clients/infrastructure_setup_component`, `servers/infrastructure_setup`): provisioning external resources, such as repositories, for students. Use `deployment` for the servers PROMPT itself runs on.                              | `fix(infrastructure-setup): refuse provider requests to internal addresses` |
| `ai`                   | The AI gateway and AI audit records (`servers/ai`, `clients/ai_component`), behind `AI_ENABLED`. The setup for AI coding agents has no scope of its own.                                                                                                             | `feat(ai): show the audit record of each AI call`                           |
| `templating`           | Course templates: creating a template and creating a course from it.                                                                                                                                                                                                 | `fix(templating): copy the phase settings into the new course`              |
| `security`             | A fix for a vulnerability, or hardening, in any area. Use it instead of the area's scope so admins find the fix in the release notes, and name the area in the subject. A vulnerable dependency uses `deps`.                                                         | `fix(security): escape student names in mail subjects`                      |
| `deployment`           | Shipping and running PROMPT: Dockerfiles, the Compose files, Traefik, the deploy workflows, release versions, the maintenance page, the `Makefile` and local stack, Keycloak and database containers, SeaweedFS, env templates and trusted certificates.             | `build(deployment): pin Traefik to v3.8.0`                                  |
| `e2e`                  | The Playwright suite in `e2e/`: its stack, fixtures, shards and specs that span several phases. Specs for a single phase use `test(<phase>)`.                                                                                                                        | `test(e2e): retry the blob report download`                                 |
| `deps`                 | Dependency updates and the Renovate config. Renovate sets it itself: `fix(deps)` for runtime dependencies, `chore(deps)` for dev dependencies, Docker images and GitHub Actions.                                                                                     | `chore(deps): update actions/checkout to v6`                                |

## Issue titles and labels

An issue title is a short summary in sentence case: capitalize only the first word. It has no type
and no scope. The affected area goes in a label instead:

- Labels and [scopes](#scopes) have the same names, e.g. `team-allocation` or `assessment`.
- Add the label of each area the issue affects.

Examples:

| Title                                             | Label             |
| ------------------------------------------------- | ----------------- |
| Show students their allocated team                | `team-allocation` |
| Keep the sticky header from overlapping the table | `assessment`      |

Existing issues keep their old titles.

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

## Draft and ready for review

The draft status says whether a PR wants a review. There is no review label.

- **Open a PR as a draft** while you are still working on it. Nobody is notified, and you can run
  `make lint` and `make test` locally instead of waiting for CI.
- **Mark it ready for review** once it is complete. Every PR that is not a draft counts as ready
  for review.

The maintainers' Discord channel gets one short message when a PR is opened as ready or leaves
draft. Drafts, bot PRs and PRs from forks post nothing, so ask for a review of a fork PR in the
channel yourself.

## Before you open the PR

- `make lint` and `make test` pass.
- Server: protected routes sit under `/api/course_phase/:coursePhaseID` with the correct roles,
  and `db/sqlc/` is regenerated and committed alongside any migration or query change.
- Client: no `any`, and shared libraries are reused over custom code.
- Tests are added or updated for the behavior you changed.
