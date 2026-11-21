# M4 Implementation Progress

## Completed Components

### 1. Delegation Token (`internal/authn/delegation.go`) ✅
- `IssueDelegation()`: Signs delegation tokens with all required claims
- `ParseDelegation()`: Validates tokens including aud, exp, act checks
- `DelegationMiddleware`: HTTP middleware for token validation
- Integration with `principal` package for context storage

### 2. Principal Package Updates (`internal/pkg/principal/principal.go`) ✅
- Added `WithRunID()` and `RunIDFrom()` helpers
- RunID storage in context for delegation tokens

### 3. Error Handling Updates (`internal/biz/errs/errs.go`) ✅
- Added `ILLEGAL_STATE_TRANSITION` error
- Added `AGENT_UNAVAILABLE` error
- Added helper functions and exported error variables

### 4. Copilot Business Logic (`internal/biz/copilot/`) ✅
- `run.go`: StartInvestigation with state transitions and compensation
- `gate.go`: Evidence gate with all validation rules:
  - Uncited claims detection
  - Reference validation (TXN, NODE, EVIDENCE)
  - Amount matching with regex parsing
  - State transitions (INVESTIGATING → PENDING_REVIEW)

### 5. Data Layer (`internal/data/`) ✅
- `agent_client.go`: AgentRunner implementation via REST
- `memory/run.go`: In-memory RunRepo implementation

### 6. MCP Tools Handler (`internal/mcphandler/tools.go`) ✅
- Created tools struct with all 5 tools:
  - `GetCaseBrief`: Returns case state, evidence, members
  - `ExpandNeighborhood`: Graph exploration
  - `TraceFunds`: Fund tracing paths
  - `RadixSearch`: Search with auto-evidence registration
  - `ProposeFinding`: Finding validation via gate
- Tool call logging

## Remaining Work

### 1. Missing Helper Methods in Existing Packages

#### adler package needs:
- `RegisterHitEvidence()`: Auto-register radix search hits as evidence
- `GetCase()`: Already exists, verify signature

#### observation package needs:
- `GetCaseMembers()`: Return list of nodes that are case members
- `GetGraph()`: Already exists, verify signature matches tool needs
- `TraceFunds()`: Already exists, verify signature matches tool needs

### 2. Agent Door Server (`internal/server/agentdoor.go`)
- Create new HTTP server on :8100
- `/mcp` endpoint with MCP StreamableHTTPHandler
- `POST /internal/v1/runs/{run_id}/events` endpoint
- Integration with delegation middleware
- **BLOCKED**: Needs MCP SDK installation (`go get github.com/modelcontextprotocol/go-sdk@v1.7.0`)

### 3. Agent Simulator (`cmd/agent-sim/`)
- Main server on :7000
- POST `/runs` endpoint
- MCP client implementation
- Scripted behavior following testdata/scenario_mule.json
- Attack mode for security testing
- **BLOCKED**: Needs MCP SDK

### 4. Service Layer Integration
- Update `internal/service/investigation.go`:
  - Add `StartInvestigation` RPC handler
  - Add `ProposeFinding` RPC handler (gRPC only, not HTTP)
- Wire up copilot usecase

### 5. Configuration Updates (`configs/config.yaml`)
- Add `agent` section with endpoint and timeout
- Add `auth.agent_audience` and `auth.allowed_agents`

### 6. Main Application Wiring (`cmd/b221/main.go`)
- Instantiate copilot usecase
- Create agent client
- Start agent door server
- Wire delegation token issuer

### 7. Tests (T4-01 through T4-41)
All 41 test cases need to be implemented covering:
- MCP tools list and schemas
- Delegation token validation
- Agent door authentication
- Evidence gate validation
- End-to-end agent simulation
- Security (attack mode)

## Blockers

### Critical Blocker: MCP SDK Installation
Cannot complete the following without running `go get`:
1. Agent door server implementation
2. Agent simulator implementation  
3. Proper MCP protocol integration
4. Tests that require MCP client

### Workaround Options
1. Request permission to run `go get github.com/modelcontextprotocol/go-sdk@v1.7.0`
2. Create manual JSON-RPC wrappers (not recommended by spec)
3. Wait for user to install SDK manually

## Next Steps (Priority Order)

1. **Install MCP SDK** (requires bash permission)
   ```bash
   go get github.com/modelcontextprotocol/go-sdk@v1.7.0
   go doc mcp.NewServer
   go doc mcp.AddTool
   go doc mcp.NewStreamableHTTPHandler
   ```

2. **Add missing helper methods** to adler and observation

3. **Implement agent door server** with proper MCP integration

4. **Implement agent simulator** following the scripted behavior

5. **Wire everything together** in main.go and service layer

6. **Write comprehensive tests** (T4-01 through T4-41)

7. **Documentation** updates in docs/PROGRESS.md

## Design Notes

### Token Flow
1. User token (aud=b221-api) → StartInvestigation
2. System issues delegation token (aud=b221-agent) with case_id and run_id
3. Agent uses delegation token for all MCP calls
4. Agent uses delegation token for event posting

### State Machine
- NEW → INVESTIGATING: StartInvestigation success
- INVESTIGATING → NEW: Agent start failure (compensation)
- INVESTIGATING → PENDING_REVIEW: Finding accepted
- INVESTIGATING → INVESTIGATING: Finding rejected

### Evidence Auto-Registration
When radix_search is called, each hit automatically creates an evidence entry with:
- kind: "hit"
- status: "retrieved"
- ref_id: hit's source_id
- The evidence_id is returned in the search results

### Amount Validation Algorithm
1. Extract all amounts from claim text using regex: `(?i)\b(HKD|USD|CNY|THB)\s?([0-9][0-9,]*(?:\.[0-9]{1,2})?)`
2. For each amount, check if it matches:
   - Any individual referenced transaction amount, OR
   - The sum of all referenced transaction amounts
3. Currency must match
4. If mismatch found, reject with `CLAIM_AMOUNT_MISMATCH`

## Files Created
- internal/authn/delegation.go
- internal/biz/copilot/run.go
- internal/biz/copilot/gate.go
- internal/data/agent_client.go
- internal/data/memory/run.go
- internal/mcphandler/tools.go

## Files Modified
- internal/pkg/principal/principal.go
- internal/biz/errs/errs.go

## Files To Create
- internal/server/agentdoor.go
- cmd/agent-sim/main.go
- <test files for T4-01 through T4-41>

## Files To Modify
- internal/service/investigation.go
- internal/biz/adler/usecase.go (add RegisterHitEvidence)
- internal/biz/observation/usecase.go (add GetCaseMembers if missing)
- cmd/b221/main.go
- configs/config.yaml
- go.mod (add MCP SDK)
- docs/PROGRESS.md
