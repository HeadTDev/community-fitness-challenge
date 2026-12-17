# Community Fitness Challenge 🚀

A real-time fitness challenge platform: a Go backend with iOS and Android clients.

## 🏗️ Architecture
- **Backend:** Go 1.26 (Clean Architecture)
- **Mobile:** iOS + Android; the client stack is decided in sprint H2 (see `docs/DEVPLAN.md`)
- **Infra (dev):** LocalStack (S3, SQS, SES, Secrets Manager), nginx
- **Database:** PostgreSQL 18 + Redis 8

Project status, findings and the roadmap: `docs/AUDIT.md`, `docs/DEVPLAN.md`.

## 🛠️ Local Setup

Requirements: Docker (Compose v2), `make`, and a LocalStack auth token. Go 1.26+ only if you
run tests or tools on the host.

1. Create your environment file and fill in the secrets (the file is git-ignored):
   ```sh
   cp .env.example .env
   openssl rand -hex 32   # -> JWT_SECRET
   openssl rand -hex 24   # -> DB_PASSWORD (hex only)
   ```
   Also set `LOCALSTACK_AUTH_TOKEN`. `.env.example` documents every key.
2. Start the stack (builds images, runs migrations, provisions LocalStack):
   ```sh
   make up
   ```
3. Optional sample data, then the end-to-end smoke check:
   ```sh
   make seed
   make verify
   ```

Endpoints: API `http://localhost:8080` (host only), nginx `http://localhost` (use this from a
phone on the LAN via the machine's IP), WebSocket `ws://localhost/ws/`.

With `ENABLE_DEV_AUTH=true`, `POST /auth/register-dev` returns tokens for a new participant
user. It is for local development only; the API refuses to start with it in production.

## 🧪 Tests and checks

```sh
make test                      # Go tests inside the api container, against the compose DB
cd backend && go test ./...    # on the host; repository tests start Postgres via testcontainers
```

CI (`.github/workflows/ci.yml`) runs gofmt, `go vet`, golangci-lint, govulncheck and
`go test -race` on every pull request and on `main`.

After changing `go.mod`, rebuild the images (`make up` does): the `migrate` container has no
internet access and relies on modules downloaded at build time.

## 📜 License
This project is licensed under the Apache License 2.0 - see the [LICENSE](LICENSE) file for details.
