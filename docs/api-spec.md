# API

The public contract is already in the Go module:

- Proto: `221b-go/api/b221/v1/investigation.proto`
- OpenAPI: `221b-go/openapi.yaml`

Dev tokens come from `221b-go/cmd/devtoken`. The web client documents the ingest call in `221b-web/README.md`.

The agent skeleton:

- `GET /health` → `{"status":"ok"}`
- `POST /query` with `{"text":"..."}` → `{"result":"Received: ..."}`
