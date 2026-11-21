#!/usr/bin/env bash
#
# M5 Demo Script: runs through the complete 9-step scenario from §7

set -euo pipefail

BASE_URL="${BASE_URL:-http://127.0.0.1:8000}"
AGENT_URL="${AGENT_URL:-http://127.0.0.1:7000}"
SECRET="${B221_DEV_JWT_SECRET:-dev-only-change-me}"
FIXTURE="${FIXTURE:-testdata/scenario_mule.json}"

echo "==> Step 1: Generate tokens for Alice (analyst+mlro) and Bob (mlro)"
ALICE=$(go run ./cmd/devtoken -sub alice -roles analyst,mlro -tenant bank-hk-01 -secret "$SECRET")
BOB=$(go run ./cmd/devtoken -sub bob -roles mlro -tenant bank-hk-01 -secret "$SECRET")

echo "==> Step 2: Start watching case-2 events in background"
curl -N -H "Authorization: Bearer $ALICE" "$BASE_URL/v1/cases/case-2/events" 2>/dev/null | while read -r line; do
	echo "  [WATCH] $line"
done &
WATCH_PID=$!
trap "kill $WATCH_PID 2>/dev/null || true" EXIT

sleep 1

echo "==> Step 3: Ingest fixture alerts via alert-sim"
go run ./cmd/alert-sim -fixture "$FIXTURE" -once
echo "  Expected: 1 created, 2 appended, 1 dup, 2 DLQ"

sleep 2

echo "==> Step 4: Get case-2 graph"
curl -s -H "Authorization: Bearer $ALICE" "$BASE_URL/v1/cases/case-2/graph?max_hops=2" | \
	jq -r '.nodes | length as $n | .edges | length as $e | "  Nodes: \($n), Edges: \($e)"'
echo "  Should see same_name_candidate edges, no auto-merge"

echo "==> Step 5: Start investigation on case-2"
RUN=$(curl -s -X POST -H "Authorization: Bearer $ALICE" \
	-H "Content-Type: application/json" \
	-d '{"case_id":"case-2","question":""}' \
	"$BASE_URL/v1/cases/case-2/investigate" | jq -r '.run_id')
echo "  Run ID: $RUN"

echo "==> Step 6: Wait for agent to complete (watch for finding.rejected, then finding.accepted)"
sleep 10

# Check state
STATE=$(curl -s -H "Authorization: Bearer $ALICE" "$BASE_URL/v1/cases/case-2" | jq -r '.state')
echo "  Case state: $STATE (expected: CASE_STATE_PENDING_REVIEW)"

echo "==> Step 7: Try agent-sim in attack mode (should see 403 errors)"
go run ./cmd/agent-sim -attack -case case-2 || echo "  Attack mode correctly rejected"

echo "==> Step 8: Get current case version for optimistic locking"
VERSION=$(curl -s -H "Authorization: Bearer $ALICE" "$BASE_URL/v1/cases/case-2" | jq -r '.version')

echo "==> Step 9: Alice submits review (STR)"
curl -s -X POST -H "Authorization: Bearer $ALICE" \
	-H "Content-Type: application/json" \
	-d "{\"case_id\":\"case-2\",\"recommendation\":\"STR\",\"note\":\"suspicious layering\",\"expected_version\":$VERSION}" \
	"$BASE_URL/v1/cases/case-2/review/submit" | jq -r '.state'
echo "  State should be CASE_STATE_PENDING_APPROVAL"

sleep 1

# Update version
VERSION=$((VERSION + 1))

echo "==> Step 10: Alice tries to approve (should fail: four-eyes violation)"
curl -s -X POST -H "Authorization: Bearer $ALICE" \
	-H "Content-Type: application/json" \
	-d "{\"case_id\":\"case-2\",\"decision\":\"APPROVE\",\"note\":\"looks good\",\"expected_version\":$VERSION}" \
	"$BASE_URL/v1/cases/case-2/review/approve" 2>&1 | grep -q "FOUR_EYES_VIOLATION" \
	&& echo "  ✓ Four-eyes violation correctly detected" \
	|| echo "  ✗ Expected four-eyes violation"

echo "==> Step 11: Bob approves"
FINAL=$(curl -s -X POST -H "Authorization: Bearer $BOB" \
	-H "Content-Type: application/json" \
	-d "{\"case_id\":\"case-2\",\"decision\":\"APPROVE\",\"note\":\"approved\",\"expected_version\":$VERSION}" \
	"$BASE_URL/v1/cases/case-2/review/approve" | jq -r '.state')
echo "  Final state: $FINAL (expected: CASE_STATE_CLOSED_STR)"

echo "==> Step 12: Verify audit chain"
curl -s -H "Authorization: Bearer $ALICE" "$BASE_URL/v1/cases/case-2/audit/verify" | \
	jq -r 'if .ok then "  ✓ Audit chain valid, \(.events) events" else "  ✗ Audit chain broken at seq \(.broken_at_seq)" end'

echo ""
echo "==> Demo complete!"
kill $WATCH_PID 2>/dev/null || true
