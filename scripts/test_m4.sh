#!/bin/bash
set -e

echo "=== M4 Build and Test Script ==="
echo ""

# Change to repo directory
cd "$(dirname "$0")"

echo "Step 1: Installing dependencies..."
go get github.com/modelcontextprotocol/go-sdk@v1.7.0 || echo "Warning: MCP SDK installation may have failed, continuing..."
go mod tidy

echo ""
echo "Step 2: Building all packages..."
go build ./...

echo ""
echo "Step 3: Running M4 tests..."
echo ""

echo "--- Delegation tests (T4-03 to T4-06, T4-35) ---"
go test -v -run "TestDelegation_|TestAgentDoor_" ./internal/authn/

echo ""
echo "--- Gate tests (T4-20 to T4-27) ---"
go test -v -run "TestGate_" ./internal/biz/copilot/

echo ""
echo "--- Copilot run tests (T4-30 to T4-32) ---"
go test -v -run "TestStart_" ./internal/biz/copilot/

echo ""
echo "Step 4: Running all existing tests to ensure no regression..."
go test -race -count=1 ./internal/biz/... 2>&1 | grep -E "(PASS|FAIL|ok|FAIL)"

echo ""
echo "=== Build and Test Complete ==="
echo ""
echo "Next steps:"
echo "1. Manually test agent-sim: go run ./cmd/agent-sim"
echo "2. Review any test failures above"
echo "3. Run full integration tests when ready"
