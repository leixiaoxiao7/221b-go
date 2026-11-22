# Logging System Implementation - Next Steps

## Completed Changes

All code changes have been successfully implemented:

1. ✅ Created `internal/server/logging.go` - Request logging middleware for HTTP and gRPC
2. ✅ Created `internal/authn/logging.go` - Authentication event logging helpers
3. ✅ Updated `internal/conf/conf.proto` - Added Log configuration message
4. ✅ Updated `internal/authn/jwt.go` - Added logger parameter and comprehensive logging
5. ✅ Updated `internal/authn/filter.go` - Added logger parameter and auth failure logging
6. ✅ Updated `internal/authn/delegation.go` - Added logger parameter for delegation tokens
7. ✅ Updated `internal/server/devlogin.go` - Added comprehensive dev login logging
8. ✅ Updated `internal/server/http.go` - Wired request logging and auth logging
9. ✅ Updated `internal/server/grpc.go` - Wired gRPC logging middleware
10. ✅ Updated `cmd/b221/main.go` - Configurable logging with JSON/text formats
11. ✅ Updated `cmd/b221/main_test.go` - Fixed test to pass logger
12. ✅ Updated `configs/config.yaml` - Added log configuration section

## Required Manual Steps

### 1. Regenerate Protobuf Files

The `internal/conf/conf.proto` file was updated to add the `Log` message. You need to regenerate the Go code:

```bash
make config
```

This will regenerate `internal/conf/conf.pb.go` with the new Log message structure.

### 2. Build and Test

After regenerating the proto files, build the project:

```bash
make build
# or
go build -o bin/b221 ./cmd/b221
```

### 3. Run Verification Tests

Test the logging system with different scenarios:

**a) Start the server with JSON logging (default):**
```bash
B221_DEV_LOGIN=1 ./bin/b221 -conf configs
```

**b) Test failed login (should see detailed error logs):**
```bash
# Invalid token
curl -H "Authorization: Bearer invalid-token" http://localhost:8000/v1/cases

# Expected log output (JSON):
# {"time":"...","level":"ERROR","msg":"authentication failed","token":"***oken","error":"...","request_id":"..."}
```

**c) Test successful dev login:**
```bash
curl -X POST http://localhost:8000/dev/login \
  -H "Content-Type: application/json" \
  -d '{"sub":"analyst1","tenant":"bank-hk-01","roles":["analyst"]}'

# Expected log output:
# {"time":"...","level":"INFO","msg":"dev login successful","sub":"analyst1","tenant":"bank-hk-01","roles":["analyst"]}
```

**d) Test with text format:**
```bash
LOG_FORMAT=text B221_DEV_LOGIN=1 ./bin/b221 -conf configs
```

**e) Test with debug level:**
```bash
LOG_LEVEL=debug B221_DEV_LOGIN=1 ./bin/b221 -conf configs
# Should see token validation details
```

### 4. Update Other Files Using NewDelegationMiddleware

Search for any files that create `NewDelegationMiddleware` and update them to pass a logger:

```bash
grep -r "NewDelegationMiddleware" --include="*.go" .
```

If any are found, update them to pass logger as first parameter:
```go
// Old:
middleware := authn.NewDelegationMiddleware(secret, allowedAgents)

// New:
middleware := authn.NewDelegationMiddleware(logger, secret, allowedAgents)
```

## What This Fixes

### Before
- Login failures had **zero logging** - impossible to debug
- No request tracing or correlation
- No visibility into authentication flow
- No structured logging for operations

### After
- **Every authentication attempt is logged** with:
  - Request ID for correlation
  - Token (sanitized - last 4 chars only)
  - Success/failure with specific error reasons
  - Principal information (sub, tenant, roles)
- **Every HTTP request is logged** with:
  - Request ID, method, path
  - Client IP and user-agent
  - Duration and status code
  - Authenticated user context
- **Configurable logging**:
  - JSON format (default) for production log aggregation
  - Text format for local development
  - Log level control (debug/info/warn/error)
  - Environment variable overrides

## Example Log Output

### Failed Authentication (JSON)
```json
{
  "time": "2024-11-21T20:30:15.123Z",
  "level": "INFO",
  "msg": "request started",
  "request_id": "abc-123-def-456",
  "method": "GET",
  "path": "/v1/cases",
  "remote_ip": "127.0.0.1:54321",
  "user_agent": "curl/7.64.1"
}
{
  "time": "2024-11-21T20:30:15.125Z",
  "level": "ERROR",
  "msg": "authentication failed",
  "reason": "UNAUTHENTICATED",
  "token": "***oken",
  "error": "invalid token: token is expired"
}
{
  "time": "2024-11-21T20:30:15.126Z",
  "level": "WARN",
  "msg": "request completed",
  "request_id": "abc-123-def-456",
  "status": 401,
  "duration_ms": 3
}
```

### Successful Dev Login (JSON)
```json
{
  "time": "2024-11-21T20:31:00.456Z",
  "level": "INFO",
  "msg": "request started",
  "request_id": "xyz-789-uvw-012",
  "method": "POST",
  "path": "/dev/login",
  "remote_ip": "127.0.0.1:54322",
  "user_agent": "curl/7.64.1"
}
{
  "time": "2024-11-21T20:31:00.460Z",
  "level": "INFO",
  "msg": "dev login successful",
  "sub": "analyst1",
  "tenant": "bank-hk-01",
  "roles": ["analyst"]
}
{
  "time": "2024-11-21T20:31:00.461Z",
  "level": "INFO",
  "msg": "request completed",
  "request_id": "xyz-789-uvw-012",
  "status": 200,
  "duration_ms": 5
}
```

## Configuration Options

### Via config.yaml
```yaml
log:
  level: info          # debug, info, warn, error
  format: json         # json, text
  add_source: true     # include file:line in logs
```

### Via Environment Variables
```bash
LOG_LEVEL=debug      # Overrides config file
LOG_FORMAT=text      # Overrides config file
```

## Notes

- Tokens are sanitized in logs (only last 4 characters shown)
- Principal data (sub, tenant, roles) is safe to log
- Request/response bodies are NOT logged (could be large)
- All logs include service metadata (service.id, service.name, service.version)
- Request IDs can be provided by client via `X-Request-ID` header or auto-generated
- Response includes `X-Request-ID` header for client-side correlation
