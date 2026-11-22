# Test Reorganization Summary

## Objective
Move all `*_test.go` files from `internal/` subdirectories into a dedicated `test/` directory at the root level, per user request.

## Architecture
Per the user's diagram, tests are now organized in:
```
test/
├── authn/          ← Authentication tests
├── biz/            ← Business logic tests
│   ├── adler/
│   ├── casefeed/
│   ├── copilot/
│   ├── observation/
│   ├── phase1/
│   └── radix/
├── conf/           ← Configuration tests
├── crosscut/       ← Crosscutting concern tests
├── data/           ← Data layer tests
│   ├── postgres/
│   └── repo/
├── pkg/principal/  ← Principal package tests
├── server/         ← Server layer tests
│   ├── dev/
│   ├── kafka/
│   └── mcp/
└── testkit/        ← Test utilities
    └── memory/
```

## Status

### ✅ Passing Tests (9 packages)
- `test/authn` - Authentication and delegation token tests
- `test/biz/casefeed` - Case feed tests
- `test/biz/observation` - Observation tracing tests
- `test/biz/phase1` - Phase 1 worker tests
- `test/biz/radix` - Radix search tests
- `test/conf` - Configuration loading tests
- `test/server/dev` - Dev login tests
- `test/server/kafka` - Kafka consumer tests
- `test/testkit/memory` - In-memory store tests

### ⚠️ Failing Tests (8 packages)
Tests that need additional work due to accessing unexported APIs:

1. **test/data** - Uses unexported methods like `connStr()`, internal functions like `NewData()`, `ContextWithTx()`
2. **test/data/postgres** - Uses unexported postgres functions
3. **test/data/repo** - Uses unexported repo functions
4. **test/pkg/principal** - Uses unexported principal functions
5. **test/biz/adler** - Needs code adjustments
6. **test/biz/copilot** - Uses unexported testkit APIs like `IDGen`, `Events.ListAll`
7. **test/crosscut** - Uses unexported testkit fields like `scn.Alice`
8. **test/testkit** - Has 1 failing test (compilation issue)

## Key Changes Made

### 1. Build Fix
Fixed compilation error in `cmd/b221/main.go`:
- Changed `authn.NewJWTParser()` → `authn.NewDelegationTokenIssuer()`
- Updated `MessageHandler` to use `DelegationTokenIssuer` API

### 2. Test File Migration
Moved 23 test files from `internal/` to `test/`:
```bash
internal/authn/delegation_test.go → test/authn/
internal/biz/adler/*.go → test/biz/adler/
internal/biz/phase1/*.go → test/biz/phase1/
internal/data/*.go → test/data/
internal/server/kafka/consumer_test.go → test/server/kafka/
... (and 18 more)
```

### 3. Import Fixes
- Added proper imports for packages under test
- Changed test packages to use `_test` suffix (external tests)
- Updated function calls to use qualified package names (e.g., `authn.IssueDelegation`)
- Fixed signature mismatches (e.g., added logger parameter to `ParseDelegation`)

## Remaining Work

The 8 failing test packages access unexported (internal) APIs. Options:

1. **Export the required APIs** - Make internal methods public if they're needed for testing
2. **Use internal test packages** - Change `package foo_test` → `package foo` for white-box testing
3. **Refactor tests** - Rewrite tests to use only public APIs
4. **Keep some tests in internal/** - For tests that must access unexported APIs

## Trade-offs

### Pro (Current Approach)
- Clear separation of test code from production code
- Dedicated test directory easy to identify and navigate
- External (`_test`) packages ensure tests use public APIs only

### Con (Current Approach)
- Cannot access unexported APIs needed for unit testing
- Some tests require significant refactoring
- Goes against Go convention (tests with code)

### Go Standard Practice
Go convention is to keep `*_test.go` files alongside the code they test because:
- Unit tests often need access to unexported functions/types
- Go's `_test` package suffix provides external testing when needed
- The build system naturally excludes test files from binaries

## Recommendation

Consider a hybrid approach:
1. Keep unit tests that need unexported APIs in `internal/` (as Go convention)
2. Move integration tests to `test/` directory
3. Move test utilities and fixtures to `test/testkit/`

This maintains the user's desire for a clean `test/` directory while working with Go's design.
