# Distributed Subdomain Enumeration Engine (ReconX)

This repository is a scaffold for a distributed subdomain enumeration engine using Go for backend and React/Next.js for the dashboard.

Quick start (development):

1. Build Go services:
X
```bash
cd /Users/deepaksharma/ReconX
go build ./...
```

2. Run master (dev)

```bash
go run ./cmd/master
```

3. Run a worker (dev)

```bash
go run ./cmd/worker
```

4. Start dashboard dev server

```bash
cd dashboard/frontend
npm install
npm run dev
```

This scaffold creates starter code for the CLI (`reconctl`), master server, worker agent, internal packages, and a Next.js dashboard.

ci-test: push verification
