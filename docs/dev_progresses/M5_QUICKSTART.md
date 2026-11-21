# M5 Quick Start Guide

## Prerequisites

1. Go 1.26.x installed
2. Docker (for Redpanda)
3. Make the demo script executable:
   ```bash
   chmod +x scripts/demo.sh
   ```

## Quick Test Commands

### 1. Verify Code Generation (T0-02)
```bash
./scripts/check_gen.sh
```

### 2. Run All Tests
```bash
make test
# or manually:
go test -race -count=1 ./...
```

### 3. Run Only M5 Tests
```bash
# State machine tests
go test -v ./internal/biz/adler -run TestStateMachine_TransitionTable

# Review workflow tests
go test -v ./internal/biz/adler -run Test.*Review
go test -v ./internal/biz/adler -run Test.*Approve

# Version conflict test
go test -v ./internal/biz/adler -run TestReview_VersionConflict

# Closed case reuse test
go test -v ./internal/biz/adler -run TestClosedCase_NewAlertOpensNewCase
```

### 4. Run Cross-Cutting Tests
```bash
# Architecture boundary check
go test -v ./internal/crosscut -run TestArch_BizImports

# Error handling
go test -v ./internal/crosscut -run TestInternalErrorsNotLeaked

# Full E2E demo test
go test -v ./internal/crosscut -run TestE2E_FullDemo
```

## Running the Live Demo

### Setup (3 Terminals)

**Terminal 1 - Redpanda:**
```bash
make demo-infra
# Wait for Redpanda to be ready (~5 seconds)
```

**Terminal 2 - Backend Service:**
```bash
cd /Users/xiaoxiaoleisfatpc/Desktop/llm_demo/softwares/221b-explore/221b-go
B221_DEV_JWT_SECRET=dev go run ./cmd/b221 -conf ./configs
```

**Terminal 3 - Agent Simulator:**
```bash
cd /Users/xiaoxiaoleisfatpc/Desktop/llm_demo/softwares/221b-explore/221b-go
go run ./cmd/agent-sim
```

### Run Demo (4th Terminal)

```bash
cd /Users/xiaoxiaoleisfatpc/Desktop/llm_demo/softwares/221b-explore/221b-go
./scripts/demo.sh
```

Expected output includes:
- ✓ Alice generates investigation on case-2
- ✓ Agent proposes finding (rejected once for amount mismatch, then accepted)
- ✓ Alice submits review (STR)
- ✓ Alice's approval attempt fails with FOUR_EYES_VIOLATION
- ✓ Bob approves successfully → CLOSED_STR
- ✓ Audit chain verified

## Verify Specific Features

### 1. State Machine Transitions
```bash
# All 7x7 combinations tested
go test -v ./internal/biz/adler -run TestStateMachine_TransitionTable
```

### 2. Four-Eyes Principle
```bash
# Should see FOUR_EYES_VIOLATION when same user approves
go test -v ./internal/biz/adler -run TestApprove_FourEyesViolation
```

### 3. Review Workflow
```bash
# STR closes to CLOSED_STR
go test -v ./internal/biz/adler -run TestApprove_STRCloses

# FP closes to CLOSED_FP
go test -v ./internal/biz/adler -run TestApprove_FPCloses

# RETURN goes back to INVESTIGATING
go test -v ./internal/biz/adler -run TestApprove_ReturnToInvestigating
```

### 4. Optimistic Locking
```bash
# Version conflicts properly detected
go test -v ./internal/biz/adler -run TestReview_VersionConflict
```

### 5. Audit Chain Integrity
```bash
# Already tested in M3, but verify it's integrated
go test -v ./internal/biz/casefeed -run TestFeed_HashChainValid
go test -v ./internal/biz/casefeed -run TestFeed_TamperDetected
```

## Check Test Coverage

```bash
# Biz layer coverage (should be ≥80%)
go test -coverprofile=coverage.out ./internal/biz/...
go tool cover -func=coverage.out | tail -1

# View HTML coverage report
go tool cover -html=coverage.out
```

## Troubleshooting

### "permission denied" on scripts/demo.sh
```bash
chmod +x scripts/demo.sh
```

### "connection refused" when running demo
Make sure all 3 services are running:
1. Redpanda (Terminal 1): `docker ps` should show redpanda container
2. b221 backend (Terminal 2): Should log "server started" on :8000, :9000, :8100
3. agent-sim (Terminal 3): Should log "listening on :7000"

### Tests fail with "case not found"
The tests use in-memory storage with fixtures. Make sure `testdata/scenario_mule.json` exists and is valid.

### Generation check fails
```bash
make api
make config
git diff
```
If there are diffs, the generated code is out of sync with proto files.

## Next Steps After M5

Once all tests pass:
1. Review `docs/PROGRESS.md` for status
2. Check `M5_COMPLETION_SUMMARY.md` for implementation details
3. M6/M7 are marked as "Later" - they involve:
   - M6: PostgreSQL, outbox, mTLS, Redis
   - M7: Real Python LangGraph agent

## Quick Validation Checklist

- [ ] `make test` passes (all tests green)
- [ ] `./scripts/check_gen.sh` succeeds (no git diffs)
- [ ] `go test -race ./...` passes (no data races)
- [ ] Demo script completes successfully
- [ ] Four-eyes violation is caught
- [ ] Audit verification returns ok=true
- [ ] State transitions follow the spec table
- [ ] Closed case keys can be reused for new cases

---

**Ready to test!** Start with `make test` to verify everything compiles and passes.
