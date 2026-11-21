# Development

```bash
git pull
make db-up          # optional; the Go server does not require it
make backend        # or make agent, make web
make test-backend   # or test-agent, test-web
```

`make test-web` runs `npm run build`. `221b-web/package.json` has no test script.

Go layering rules are in `221b-go/AGENTS.md`. Do not add PostgreSQL, Neo4j, Redis, or a real LLM client inside `221b-go` while that module is still on the in-memory milestones.
