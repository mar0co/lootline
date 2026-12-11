# Lootline

A digital game key marketplace in the style of eneba.com, built for the Eneba
internship assignment. **Demo only:** not affiliated with Eneba, no real
payments, no real keys.

- **Frontend:** React + TypeScript (Vite, React Router, TanStack Query, Tailwind)
- **Backend:** Go, three services: `api` (public), `content` and `deals` (internal)
- **Database:** PostgreSQL, one database and one login per service
- **Hosting:** Docker Compose behind Caddy, published through a Cloudflare Tunnel

## Architecture

```
browser ──> Caddy (web) ──/api──> api ──> content   (banners, homepage layout)
              │                    │  └─> deals     (time-limited discounts)
              └─ static React app  └─> its own DB
```

The homepage is assembled from blocks. The `content` service decides which
blocks appear and in what order; each block's data comes from the service that
owns it. The `api` fetches them in parallel with a short timeout, so a slow or
broken service removes one block instead of breaking the page.

## Run everything with Docker

```powershell
Copy-Item .env.example .env   # then fill in the passwords
docker compose up -d --build
```

Fill the databases with the demo catalog (once):

```powershell
docker compose run --rm seed
```

Open http://localhost:8088. Health of every part: http://localhost:8088/api/health

## Game data

Real game names, covers and artwork come from [IGDB](https://www.igdb.com/).
`cmd/igdb-import` downloads them once into `backend/seeddata/games.json`, which is
committed, so nothing else needs IGDB credentials. `cmd/seed` turns that file
into a marketplace (sellers, offers per platform and region, prices, encrypted
keys, banners, deals) with a fixed random seed, so every environment gets the
same catalog.

```powershell
cd backend; go run ./cmd/igdb-import   # needs IGDB_CLIENT_ID/SECRET in .env
cd backend; go run ./cmd/seed -reset   # local dev: reseed all three databases
```

## Local development

Postgres in Docker, Go and Vite on the host (fast reloads):

```powershell
docker compose up -d postgres
cd backend; go run ./cmd/content    # terminal 1  (:8081)
cd backend; go run ./cmd/deals      # terminal 2  (:8082)
cd backend; go run ./cmd/api        # terminal 3  (:8080)
cd frontend; npm install; npm run dev   # terminal 4  (http://localhost:5173)
```

The Go services read the repo's `.env` automatically. Vite forwards `/api` to `:8080`.

## Tests

```powershell
cd backend; go test ./...          # unit tests; DB tests run when TEST_DATABASE_URL is set
cd frontend; npm test              # component and logic tests
```

CI (`.github/workflows/ci.yml`) runs the Go tests against a real Postgres, the
frontend tests, the type check and the Docker build on every push.

## Deployment

See [docs/deploy-homelab.md](docs/deploy-homelab.md).

## AI chat history

The full conversation with the coding agent is exported automatically to
[docs/ai-log/](docs/ai-log/) (see `tools/ai-log/`).
