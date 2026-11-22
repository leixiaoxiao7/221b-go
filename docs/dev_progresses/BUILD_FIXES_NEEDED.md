# Build Fixes Needed

## Status: ✅ Fixed 2/6 Build Errors

### ✅ Fixed

1. **internal/authn/delegation.go:4** - Removed unused `context` import
2. **internal/biz/adler/statemachine.go:5** - Removed unused `time` import

### ❌ Remaining Build Errors

#### 1. cmd/agent-sim/main.go:11
```
"os" imported and not used
```

**Fix:** Remove unused `os` import from cmd/agent-sim/main.go

#### 2. internal/data/memory/run.go:22
```
cannot use store.mu (variable of struct type "sync".RWMutex) as *"sync".RWMutex value in struct literal
```

**Issue:** Type mismatch - trying to pass `sync.RWMutex` value where pointer is expected.

**Fix:** Change to `mu: &store.mu` or adjust the struct field type

#### 3-5. internal/data/memory/run.go:30,50,67
```
undefined: getTx
```

**Issue:** Missing helper function `getTx`

**Fix:** Either:
- Implement `getTx` helper function
- Or use the correct transaction retrieval pattern from other repo files

## Next Steps

1. Fix agent-sim import
2. Fix run.go transaction handling pattern to match case.go, graph.go, etc.
3. Run full build again
4. Run test suite

## Commands

```bash
# Fix imports
go fmt ./...

# Test build
go build ./...

# Run tests after build passes
go test -race -count=1 ./...
```
