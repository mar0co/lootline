# Lootline

A digital game key marketplace in the style of eneba.com, built for the Eneba
internship assignment. **Demo only:** not affiliated with Eneba, no real
payments, no real keys.

**Live: https://lootline.tailb014c4.ts.net** (make an account with any
made-up email address; no confirmation is sent)

- **Frontend:** React + TypeScript (Vite, React Router, TanStack Query, Tailwind)
- **Backend:** Go, three services: `api` (public), `content` and `deals` (internal)
- **Database:** PostgreSQL, one database and one login per service
- **Hosting:** Docker Compose behind Caddy, published through Tailscale Funnel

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

## What is in it

| Part | What it does |
|---|---|
| Homepage | Banner, deals with countdowns and best sellers, all sent by the backend |
| Store | Filters by platform, region and price, sorting, and pages |
| Search | In the header of every page; copes with typos ("elden rng") and partial names |
| Product page | Offers from several sellers, in stock and cheapest first |
| Checkout | Cart, simulated payment (you pick success, decline or outage), then the key |
| Accounts | Sign-up, login and order history; checkout needs an account |

## Choices, and why

The assignment says a few features done well beat many small ones, so most of
the work went into **buying safely**:

- **The server decides every price.** The cart holds only offers and
  quantities. If a price changed while you were shopping, you are asked first.
- **No key is sold twice.** An order reserves real keys for 15 minutes, using
  Postgres row locks (`FOR UPDATE SKIP LOCKED`). A test has 40 buyers fight
  over 11 keys at once.
- **No double charges.** Each checkout has an idempotency key, so a double
  click gives the same order, and the database allows one approved payment each.
- **A failed payment loses nothing.** The keys stay reserved and you can retry.
- **Game keys are encrypted** (AES-256-GCM) in the database; passwords are
  hashed with argon2id.

| Choice | Reason |
|---|---|
| Three services, not one | The assignment wants homepage blocks to have their own backend. If `deals` is down, the shop still sells at normal prices. |
| REST, not GraphQL | Few, simple pages; easy to read, test and cache. |
| Postgres for search | Its `pg_trgm` extension handles typos, so there is no search engine to run. |
| Login cookie, not JWT | JavaScript cannot read it, and logging out really ends the session. |
| Simulated payment | Lets you try a decline or an outage, which a test card makes harder. |
| Self-hosted | Free, always on, and no cold starts. Tailscale Funnel gives it HTTPS without opening any ports. |

Left out on purpose: seller accounts, email confirmation, refunds and reviews.
Limits to know about: rate limits are kept in memory, so running several copies
of `api` would need a shared store; an account can buy 20 keys a day.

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
