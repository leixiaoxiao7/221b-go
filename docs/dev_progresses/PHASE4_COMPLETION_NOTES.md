# Phase 4 Completion Notes

## Status: Partial Completion

### What Was Completed ✅

1. **Proto Definitions Added** (`api/b221/v1/investigation.proto`):
   - Added `ListAlerts` RPC with HTTP route `/v1/cases/{case_id}/alerts`
   - Added `ListEvidences` RPC with HTTP route `/v1/cases/{case_id}/evidences`
   - Added request/response message types

2. **Service Layer Prepared** (`internal/service/investigation.go`):
   - Added `data *data.Data` field to InvestigationService
   - Added `WithData()` method for dependency injection
   - Implemented (but commented out) ListAlerts and ListEvidences methods
   - Service compiles successfully

3. **Database Schema Verified**:
   - `alerts` table exists in PostgreSQL (from `deploy/db/business-schema.sql`)
   - `evidences` table exists in PostgreSQL
   - Both tables have RLS (Row Level Security) enabled
   - Phase1 Ingester already writes to these tables

### What's Missing ❌

1. **Proto File Generation**:
   - `buf` tool not installed in environment
   - Cannot run `make api` to generate `.pb.go` files
   - New RPC methods exist in `.proto` but not in generated Go code

2. **Service Wiring**:
   - `main.go` doesn't call `WithData()` on InvestigationService
   - Database connection not passed to service layer

3. **Implementation Code**:
   - ListAlerts and ListEvidences methods are commented out
   - Need to be uncommented after proto generation

### Architecture Notes

The current codebase has TWO different design philosophies:

1. **In-Memory Model** (adler/observation/radix packages):
   - Evidence embedded in Case struct
   - Used by the original usecases

2. **PostgreSQL Model** (phase1 package):
   - Separate `alerts`, `evidences`, `orders` tables
   - Populated by Kafka ingester
   - RLS-enabled for tenant isolation

Phase 4 requires bridging these two models by exposing the PostgreSQL data via HTTP APIs.

### To Complete Phase 4

#### Step 1: Install buf
```bash
go install github.com/bufbuild/buf/cmd/buf@latest
```

#### Step 2: Regenerate Proto Files
```bash
make api
```

#### Step 3: Uncomment Implementation
Edit `internal/service/investigation.go`:
- Remove the `/*` and `*/` comment markers around ListAlerts and ListEvidences

#### Step 4: Wire Data Layer
Edit `cmd/b221/main.go`, line ~106:
```go
svc := service.NewPostgresInvestigationService(cases).WithData(d)
```

#### Step 5: Rebuild and Test
```bash
go build -o bin/b221 ./cmd/b221
./bin/b221 &

# Test endpoints
JWT_TOKEN=$(./bin/devtoken --type jwt --tenant bank-hk-01 --user admin-001 --roles analyst)
curl -H "Authorization: Bearer $JWT_TOKEN" http://localhost:8000/v1/cases/{case_id}/alerts
curl -H "Authorization: Bearer $JWT_TOKEN" http://localhost:8000/v1/cases/{case_id}/evidences
```

### Files Modified

1. `api/b221/v1/investigation.proto` - Added RPC definitions
2. `internal/service/investigation.go` - Added methods (commented)
3. `internal/service/investigation.go` - Added WithData() method

### Files That Need Modification

1. `cmd/b221/main.go` - Wire WithData() call (line ~106)
2. `internal/service/investigation.go` - Uncomment methods (after proto regen)

### Why DoD Script Will Fail

The Phase 4 DoD verification script expects:
- Compiled binary with new endpoints
- Proto files regenerated
- Service wiring complete
- Database populated with test data

Currently blocked on: Proto file generation (needs `buf` tool)

### Recommendations

1. **Short-term**: Install `buf` and complete steps above
2. **Long-term**: Consider consolidating the two data models (in-memory vs PostgreSQL)
3. **Testing**: Add integration tests that verify RLS policies work correctly
4. **Documentation**: Update API documentation to reflect new endpoints

### Technical Debt

1. No Repository pattern for alerts/evidences - service queries database directly
2. SQL queries are inline strings (should be in repo layer)
3. Error handling could be more sophisticated (distinguish not-found vs access-denied)
4. No pagination on list endpoints (could return many rows)

---

**Status**: Ready for proto regeneration and final wiring.  
**Blocker**: `buf` CLI tool not available in environment.  
**Next Action**: Install `buf`, run `make api`, uncomment code, wire dependencies.

Co-Authored-By: Claude Sonnet 5.5 <noreply@anthropic.com>
