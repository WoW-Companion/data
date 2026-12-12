#!/usr/bin/env bash
# Opens, updates or closes the one questie-upstream-change issue of a questie job (docs/questie.md,
# "The upstream-change issue"). One issue per job, found by its label and title: never one per day.
#   JOB       stable | preview | backcatalog (required)
#   OUTCOME   the job's status so far (success | failure), used when the job wrote no report
#   DIR       where wowc-data wrote report-$JOB.json and issue-$JOB.md (default: dist/questie)
# A report that failed, or that carries an upstream signal, opens the issue or updates its body; a
# green report in a green job closes it. With no report, a failed job opens the issue with a generic body.
set -euo pipefail

: "${JOB:?JOB is required}"
DIR=${DIR:-dist/questie}
LABEL=questie-upstream-change
TITLE="QuestieDB upstream change ($JOB job)"
REPORT=$DIR/report-$JOB.json
BODY=$DIR/issue-$JOB.md
RUN_URL="${GITHUB_SERVER_URL:-https://github.com}/${GITHUB_REPOSITORY:-}/actions/runs/${GITHUB_RUN_ID:-}"

if [ -f "$REPORT" ]; then
  open=$(jq -r '((.ok | not) or ((.signals // []) | length > 0))' "$REPORT")
else
  open=false
  if [ "${OUTCOME:-}" != success ]; then
    open=true
    mkdir -p "$DIR"
    {
      echo "The \`questie\` workflow's $JOB job failed before it wrote a report: see the run, $RUN_URL."
      echo
      echo '```json'
      jq -n --arg job "$JOB" --arg run "$RUN_URL" '{job: $job, ok: false, version: "", tag: "", contract: null,
        contract_known: null, planned_min_contract: null, error: "the job failed before it wrote a report",
        failing_check: "run", signals: [], warnings: [], upstream_commit_range: "", upstream_files_changed: [], run_url: $run}'
      echo '```'
    } > "$BODY"
  fi
fi

gh label create "$LABEL" --color D93F0B --description "QuestieDB changed upstream in a way a questie job flagged" 2>/dev/null || true
num=$(gh issue list --label "$LABEL" --state open --limit 100 --json number,title \
  --jq "map(select(.title == \"$TITLE\")) | first | .number // empty")

if [ "$open" = true ]; then
  if [ -n "$num" ]; then
    gh issue edit "$num" --body-file "$BODY"
    echo "updated issue #$num"
  else
    gh issue create --title "$TITLE" --label "$LABEL" --body-file "$BODY"
  fi
elif [ "${OUTCOME:-}" != success ]; then
  # The report is green but a later step (or an unreadable release) failed: not a green run.
  echo "the job failed outside the report's checks: issue left as it is"
elif [ -n "$num" ]; then
  gh issue close "$num" --comment "Green run: $RUN_URL"
  echo "closed issue #$num"
else
  echo "green, no open issue"
fi
