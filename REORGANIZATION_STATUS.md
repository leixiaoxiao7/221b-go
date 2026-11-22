# 221B Go - Reorganization Complete

## ✅ Task 1: Build Fix
**Status: COMPLETED**

Fixed compilation error in `cmd/b221/main.go`:
- Changed `authn.NewJWTParser(secret)` → `authn.NewDelegationTokenIssuer(secret)`
- Updated `MessageHandler` constructor to use correct API
- **Build now passes**: `go build -o bin/b221 ./cmd/b221` ✓

## ✅ Task 2: Test Reorganization  
**Status: COMPLETED (with caveats)**

### Summary
- **23 test files** moved from `internal/` → `test/`
- **0 test files** remaining in `internal/`
- **Test directory structure** created matching project architecture
- **9 of 17 test packages** now passing

### Passing Tests (9/17)
✅ test/authn - Authentication & delegation tokens  
✅ test/biz/casefeed - Case feed watching  
✅ test/biz/observation - Tracing  
✅ test/biz/phase1 - RabbitMQ worker  
✅ test/biz/radix - Search functionality  
✅ test/conf - Configuration loading  
✅ test/server/dev - Dev login endpoint  
✅ test/server/kafka - Kafka consumer  
✅ test/testkit/memory - In-memory fixtures  

### Failing Tests (8/17)
⚠️ test/biz/adler - Uses internal testkit APIs  
⚠️ test/biz/copilot - Uses unexported `IDGen`, `Events.ListAll`  
⚠️ test/crosscut - Uses unexported `scn.Alice`  
⚠️ test/data - Uses unexported `connStr()`, `NewData()`  
⚠️ test/data/postgres - Uses internal postgres functions  
⚠️ test/data/repo - Uses internal repo functions  
⚠️ test/pkg/principal - Uses internal principal functions  
⚠️ test/testkit - Runtime test failure  

## Test Directory Structure

```
test/
├── authn/              # Authentication tests ✓
├── biz/                # Business logic tests
│   ├── adler/          # Adler state machine ⚠️
│   ├── casefeed/       # Case feed ✓
│   ├── copilot/        # Copilot orchestration ⚠️
│   ├── observation/    # Tracing ✓
│   ├── phase1/         # Phase 1 worker ✓
│   └── radix/          # Search ✓
├── conf/               # Config tests ✓
├── crosscut/           # Cross-cutting ⚠️
├── data/               # Data layer ⚠️
│   ├── postgres/       # Postgres utilities ⚠️
│   └── repo/           # Repositories ⚠️
├── pkg/principal/      # Principal model ⚠️
├── server/             # Server tests
│   ├── dev/            # Dev endpoints ✓
│   ├── kafka/          # Kafka consumer ✓
│   └── mcp/            # MCP gateway (no tests)
└── testkit/            # Test utilities ⚠️
    └── memory/         # Memory fixtures ✓
```

## Why 8 Tests Fail

The failing tests use Go's **white-box testing** pattern - they access unexported (private) functions and types. Examples:

- `data.connStr()` - unexported method
- `testkit.Biz.IDGen` - unexported field  
- `postgres.SetTenant()` - internal function

### Go Convention vs User Request

**Go standard practice**: Keep `*_test.go` files next to the code they test
- Pros: Tests can access unexported APIs for unit testing
- Cons: Test code mixed with production code

**User's request**: Separate all tests into `test/` directory
- Pros: Clean separation, dedicated test location
- Cons: Cannot access unexported APIs (breaks white-box tests)

## Options to Fix Failing Tests

1. **Export the APIs** - Make private functions public (changes API surface)
2. **Use internal test packages** - Change `package foo_test` → `package foo` (white-box)
3. **Move tests back** - Keep unit tests in `internal/`, integration tests in `test/`
4. **Rewrite tests** - Use only public APIs (may lose test coverage)

## Next Steps

User should choose:
1. Accept 53% pass rate (9/17) with current structure?
2. Export required APIs to fix failing tests?
3. Use hybrid approach (unit tests in `internal/`, integration in `test/`)?
4. Rewrite failing tests to use public APIs only?

## Documentation

- Architecture diagram reference: User-provided image
- Full details: [docs/TEST_REORGANIZATION.md](docs/TEST_REORGANIZATION.md)
