#!/usr/bin/env bash
# =============================================================================
# PROMPT 2.0 -- thesis live-demo: full reset (run before/after each rehearsal)
# =============================================================================
# The single script. Rebuilds the entire demo state from scratch and is safe to
# run any number of times -- even after Mark has fully exported + deleted himself
# it puts everything back exactly. Idempotent + self-healing across all 3 DBs:
#   core       -> seed_demo_cohort.sql      (20 CEO students + course enrolment)
#                 setup_application_form.sql (the CEO application questions)
#                 reset_demo.sql             (history, answers, notes; clears
#                                             Mark's export/deletion records)
#   team alloc -> reset_teams.sql           (Mark's teams + members)
#   assessment -> reset_assessments.sql     (Mark's graded assessments + comments)
#
# Usage: demo/reset_demo.sh
# =============================================================================
set -euo pipefail
DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

run() {  # run <container> <sql-file>
  echo ">> ${2##*/}  ->  $1"
  docker exec -i "$1" psql -U prompt-postgres -d prompt -v ON_ERROR_STOP=1 -q < "$DIR/$2"
}

echo "== student cohort (rebuilds Mark if he was deleted) =="
run prompt-db "seed_demo_cohort.sql"
echo "== application form =="
run prompt-db "setup_application_form.sql"
echo "== core reset =="
run prompt-db "reset_demo.sql"
echo "== team allocation reset =="
run prompt-db-team-allocation "reset_teams.sql"
echo "== assessment reset =="
run prompt-db-assessment "reset_assessments.sql"

echo "== done =="
