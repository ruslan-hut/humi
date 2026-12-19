# humi

Home humidity and temperature monitoring. A handful of battery-powered sensor
nodes (2–5) report to a small self-hosted service; a mobile-first dashboard
shows the current state of every room and how it changed over time.

```
[ESP32-C3 + SHT41]  --HTTPS POST /api/v1/readings-->  [Go service]  -->  [SQLite]
   battery, deep sleep                                     |
   wake → measure → POST → sleep                           +--> Angular PWA (dashboard)
                                                           +--> alerts (planned)
```

## What it does

- Collects relative humidity, temperature, battery voltage and WiFi signal from
  each node. Ingest also accepts a batch, so readings buffered while offline
  arrive in one request with their real measurement times.
- Shows every sensor's latest values and online/offline state, and charts any
  period with server-side bucketing, so the phone never draws more points than
  it can show.
- Per-sensor settings: name, reporting interval, humidity and temperature
  thresholds (they colour the dashboard), ingest token rotation.
- People: admin and viewer roles, single-use invite and password-reset links,
  a list of signed-in devices that can be revoked one by one.

Not built yet: sending alerts (thresholds are stored, nothing is sent),
retention and scheduled backups, the battery-powered production nodes.
`IMPLEMENTATION.md` has the full plan and the state of each phase.

## Components

**Nodes** — Seeed XIAO ESP32-C3 with an SHT41 sensor on I²C and a 2000 mAh LiPo
charged by the board itself. Arduino framework. Each wake measures, posts
over HTTPS with its own bearer token and goes back to deep sleep. Wiring,
parts and power budget: `HARDWARE.md`; build and flashing: `firmware/README.md`.

**Service** — one Go binary (`cmd/server`) that serves the API, the dashboard
build and, later, the alert ticker.

- `chi` router, `httprate` limits on ingest and sign-in, keyed by the client IP
  taken from a trusted proxy only
- SQLite (`modernc.org/sqlite`, pure Go, no cgo) with embedded migrations
- `cleanenv` YAML configuration (`config.yml`)
- Node tokens: 256-bit random, stored as SHA-256. UI sessions: opaque tokens in
  an HttpOnly, SameSite=Strict cookie, 30 days sliding, bcrypt passwords
- `nodectl` registers a node and prints its token; `userctl` prints invite and
  reset links from the shell

Everything except `/api/v1/readings` (node token) and `/api/v1/health` needs a
signed-in session.

**Dashboard** — Angular 22 PWA in `web/`: standalone components, signals,
inline SVG charts with no chart library. Installable on a phone home screen.

**Hosting** — a Linux server with systemd and nginx in front for TLS; the
service itself listens on loopback. Only the ingest endpoint has to be reachable
by the nodes. `DEPLOY.md` covers installation and CI deploys; `deploy/` holds
example configuration.

## Repository

```
cmd/            server, nodectl, userctl
entity/         domain types and JSON contracts
impl/core/      business logic
internal/       config, database, HTTP server (handlers, middleware), helpers
web/            Angular dashboard
firmware/       node sketch and a board self-test
deploy/         example config, systemd unit, nginx site, install scripts
```

## Run locally

```sh
# backend
go run ./cmd/server  -conf config.yml -log .
go run ./cmd/userctl -invite admin          # one-time link for the first admin

# frontend, proxying /api to :9820
cd web && npm install && npx ng serve
```

Open the link and pick a username and password. Sensors, people and invites are
managed from Settings from then on.

Or build once and let the Go binary serve the UI:

```sh
make all
make run          # config.yml points web.dir at web/dist/web/browser
```

Register a node and post a reading by hand:

```sh
make node SLUG=bedroom NAME=Bedroom          # prints the token once
curl -X POST localhost:9820/api/v1/readings \
  -H "Authorization: Bearer $TOKEN" \
  -d '{"rh":54.2,"temp":21.8,"vbat":3.91,"rssi":-67}'
```

Tests: `make test` (`go test -race ./...`).

## Documents

- `IMPLEMENTATION.md` — architecture decisions, API contracts, data model, phases
- `HARDWARE.md` — parts list, wiring, battery and power budget
- `firmware/README.md` — building and flashing the nodes
- `DEPLOY.md` — installing on a server and deploying from GitHub Actions
- `humidity-monitor-plan.md` — the original sketch the project started from
