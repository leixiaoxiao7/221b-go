# Interview demo

This is a demo of the investigation service, not a production 221b deployment.

## Local, without images

```bash
# terminal 1
cd 221b-go
export B221_DEV_JWT_SECRET=dev B221_DEV_LOGIN=1
go run ./cmd/b221 -conf ./configs

# terminal 2
cd 221b-web
npm install
npm run dev
```

Open http://127.0.0.1:5173. The board flow is in `221b-web/README.md`: an ingest persona seeds one alert, then an analyst persona sees the case.

## Compose

```bash
make demo
./scripts/demo.sh
```

`make demo` builds the Go image, the agent image, and the web image, and starts the database containers. The Go process still uses its in-memory store.
