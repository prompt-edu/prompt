---
title: AI Study Aggregate
sidebar_position: 65
---

# AI Study Aggregate (administration)

The evaluation study of the AI features receives one anonymized table and nothing else. An
administrator produces it with `servers/ai/db/study/aggregate.sql`, a read-only SQL script that runs
against the AI server database. Raw audit data never leaves production: the script reads the call
metadata and the oversight events, never the encrypted content, and prints counts, rates and
percentiles only.

## Running it

The script needs `psql`, which the database container ships. Copy the script to the host that runs
the AI database, then pipe it into the container:

```bash
docker exec -i prompt-db-ai sh -c 'psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" --csv -v from=2027-02-01 -v to=2027-08-01' < aggregate.sql > ai-study-aggregate.csv
```

Take the script from the release the AI server runs, because it follows that release's schema. The
AI database only runs while `AI_ENABLED=true`. In local development the container is called
`prompt-db-ai` in the main checkout and `prompt-<n>-db-ai` in a worktree's stack.

| Variable | Default | Meaning |
| --- | --- | --- |
| `from` | everything | Start of the study period, inclusive. A call counts by the time it was requested. |
| `to` | everything | End of the study period, exclusive. |
| `min_tutors` | `5` | The smallest number of distinct callers a row may describe. |

A date without an offset is read in the database's time zone. Run the script once for the whole
study period: several runs over overlapping periods can be subtracted from each other, which defeats
the small-group rule below.

Read the file before you hand it over. It has one line per group, so a check takes a minute.

## Output

One row per feature, template, template version and requested model. `course_phase` is `all` for the
whole group, a course phase id for one phase, or `other` for the phases that are too small to be
shown on their own.

| Column | Meaning |
| --- | --- |
| `tutors` | Distinct users who made a call. |
| `students` | Distinct course participations the calls were about. |
| `students_with_repeated_calls` | Students with more than one successful call, a sign that the first answer was not enough. |
| `calls`, `calls_<outcome>` | Calls in total and per outcome (`success`, `error`, `timeout`, `cancelled`, `denied`, `pending`). |
| `calls_shown` | Calls whose output reached the reviewer. |
| `calls_decided` | Calls with at least one accepted, edited or rejected suggestion. |
| `accepted`, `edited`, `rejected` | Decisions, one per suggestion. A call usually carries several. |
| `accepted_rate`, `edited_rate`, `rejected_rate` | Share of each decision among all decisions. |
| `edit_distance_p25` to `_p90` | Percentiles of the Levenshtein distance in characters between a suggestion and the text the reviewer saved. |
| `edited_up_to_10_chars` to `edited_over_100_chars` | Edited suggestions per distance range. |
| `decision_seconds_p50`, `_p90` | Time from the `shown` event of a call to each decision on it. |
| `first_token_ms_p50`, `_p90` | Time to the first byte of the answer, successful calls only. |
| `total_ms_p50`, `_p90` | Time to the complete answer, successful calls only. |
| `prompt_tokens_sum`, `_p50`, `completion_tokens_sum`, `_p50` | Token usage as the provider reported it. |

## Why the output is anonymous

- No user id, course participation id, call id or timestamp is printed, and the script does not
  read prompts or answers. The only identifier is the course phase id, which names a course and not
  a person.
- A row is printed only if at least `min_tutors` distinct users contributed to it. A group below
  that is left out entirely.
- Course phases below the threshold are merged into one `other` row. If that row is still below the
  threshold, every per-phase row of the group is withheld and only `all` remains. Otherwise the
  small phase could be computed by subtracting the visible rows from `all`.

A test (`servers/ai/db/study/aggregate_test.go`) runs the script with `psql` against the migrated
schema, so a migration that breaks it fails in CI.

## What the aggregate cannot answer

- **Ignored suggestions.** The number of suggestions in an answer is not recorded, and a suggestion
  that is neither added nor dismissed leaves no event. The rates are therefore shares of the
  decisions made, not of the suggestions shown. `calls_shown` minus `calls_decided` gives the calls
  nobody acted on.
- **Relative edit distance.** The length of a suggestion exists only inside the encrypted content,
  so the distance cannot be normalized.
- **What became of an action item.** The events do not name the action item a suggestion turned
  into, and action items written without AI live in the assessment database. The share of AI-based
  action items and later changes to them are out of reach for this script.
- **Reading time.** `decision_seconds` starts at the `shown` event and includes the time the page
  sat open. Later decisions on the same call include the time spent on earlier ones.
- **Old data.** `students` is a lower bound once content has been purged or erased, because the
  link between a call and its students goes with the content. Run the script before the metadata
  retention (`AI_AUDIT_METADATA_RETENTION_DAYS`) ends.
