# Deploy (Dokploy)

## Env

| Env | Required | Meaning |
| --- | --- | --- |
| `DATABASE_URL` | yes | SQLite DSN; compose sets it for the `api` service, do not set it in Dokploy |
| `WORKOS_CLIENT_ID` | yes | WorkOS client id (`client_...`) |
| `WORKOS_API_KEY` | yes | WorkOS secret key (`sk_...`) |
| `WORKOS_ISSUER` | yes | exact `iss` of access tokens, e.g. `https://api.workos.com/user_management/<client_id>` |
| `OWNER_EMAIL` | yes | only email allowed into the admin UI, verified in WorkOS |
| `MASTER_KEY` | yes | base64 of 32 bytes: `openssl rand -base64 32`. Encrypts provider keys at rest |
| `WORKOS_DEV_MODE` | no | `true` or `false` (anything else fails startup), default `false`. `true` stores the refresh token in localStorage; needed unless a same-site custom auth domain exists |
| `PORT` | no | listen port, default `8080`; compose sets `8080` |
| `CORS_ORIGINS` | no | comma separated allowed origins; compose does not pass it, so the SPA is same-origin only |
| `DEBUG` | no | `true` for debug logging, default `false`; compose does not pass it |

The api exits at startup if a required var is missing.

## Dokploy (h-wsl)

Single instance: https://ai-proxy-hpc.harikidev.win. No staging.

1. Create a Compose app from this repository, branch `main`, compose path `docker-compose.yml`, server `h-wsl`.
2. Autodeploy on: a push to `main` builds and deploys `api` from the repo.
3. Set the env vars above in the app's Environment tab.
4. Domain: service `api`, port `8080`, host `ai-proxy-hpc.harikidev.win`, HTTPS off (TLS ends at Cloudflare), see `my-dokploy`.

## Build

The host builds the image from the repo (`docker compose up --build`), no registry. Local: `docker compose up -d --build --wait`.

## OpenCode Go

Provider kind openai-compatible, base URL `https://opencode.ai/inference/go`. Endpoint paths (provider page): chat `/v1/chat/completions`, decision `/systemone/v1/systemone` (System One: body `{model, state, questions:{name:{type: noul|choice|score, instructions, criteria}}}`, response `answers` keyed by name). Models are rows of id and kind, e.g. `deepseek-v4.1-flash` (chat), `jev-1.14` (decision).

- `x-opencode-session` is mandatory upstream (missing: 400 `MissingSessionID`). The proxy always sends it for `opencode.ai` hosts.
- Reasoning models spend `max_tokens` on reasoning; set it high enough to leave room for the answer.

Decision models (`POST /v1/decisions`) bill at list price against the monthly cap. A path override replaces the default path for its kind and is appended to the base URL verbatim; empty = default (`/chat/completions`, `/decisions`, `/audio/transcriptions`). Providers are added and edited on their own pages (`/providers/new`, `/providers/<id>`); keys stay on the providers list. On a saved provider, the model Test button sends one real, metered request with the first enabled key, and Benchmark (chat models only) streams 5 seconds of output counted from the first token (answer or reasoning delta; fails after 60s without one), also metered, and reports tokens per second and time to first token; the token count is approximate when the upstream reports no usage before the cut-off.

## Prompt cache

Input prompt cache is the cost metric; the proxy never edits messages, tools or system bytes.

- A conversation (client session id, else a hash of its opening messages) is pinned to one provider key. Pins are persisted (table `pins_pins`, written in batches off the request path, loaded at startup, capped at 50k by least recent use) and have no hard expiry: each 2xx refreshes `last_used`.
- Fresh pin (idle shorter than the provider's `cache_affinity_seconds`, default 10 min, the window in which the provider cache is assumed alive): strict lock. If the key is busy or cooling shorter than the queue wait, the request waits for it; otherwise it moves (usage shows `break`) and the provider cache is lost.
- Stale pin (idle at least that long): soft preference. The pinned target is used only if it has room now and no higher-priority tier has room; otherwise normal routing at once, no wait, usage shows `new`.
- Streams get `stream_options.include_usage` so cache reads are visible; the extra usage chunk is stripped unless the client asked for it. Usage and hints are read per provider by a dialect (`routing/dialect*.go`): a new provider is one dialect plus one registry line.
- Dashboard (Usage): per-record and total cache hit ratio (cache read / input) and affinity break count. Virtual models and providers warn when several targets or keys can split a cache.
- OpenCode Go: cache lives per session (`x-opencode-session`, 128-token blocks) and per account, so keep a conversation on one key. Measured TTL is between 7 and 59 min, not exact; set `cache_affinity_seconds` to the fresh window you want.

## WorkOS

Dashboard, for origin `https://ai-proxy-hpc.harikidev.win` (`<domain>` below):

- Redirect URI: `https://<domain>/auth/callback`
- Sign-in endpoint (initiate login URL): `https://<domain>/auth/login`
- Sign-out redirect: `https://<domain>/`
- Web origin (CORS): `https://<domain>`. Remove any other CORS entry (e.g. localhost); compose sets no `CORS_ORIGINS`.
- Sign-up disabled; invite the `OWNER_EMAIL` account only.

## Backup

Everything lives in two volumes (names are prefixed by the Dokploy project, find them with `docker volume ls`).

- `data`: SQLite db. Consistent copy while the api runs:

  ```sh
  docker run --rm -v <project>_data:/data -v "$PWD":/backup alpine:3.23 \
    sh -c 'apk add -q sqlite && sqlite3 /data/app.db ".backup /backup/app-$(date +%F).db"'
  ```

  Restore: stop the stack, copy the file to `app.db` in the volume (`chown 10001:10001`), start.
- `MASTER_KEY`: losing or changing it makes stored provider keys unrecoverable. Keep a copy in a password manager.

## First run

Smoke needs a proxy key (step 4); before that `/v1/models` and chat fail by design.

1. Deploy; wait for `migrate` to exit 0 and `api` to be healthy.
2. `curl https://<domain>/healthz` returns 200.
3. Sign in at `https://<domain>` as `OWNER_EMAIL`.
4. Add a provider and a virtual model; create a proxy key.
5. Run the smoke test:

   ```sh
   BASE_URL=https://<domain> PROXY_KEY=<key> scripts/smoke.sh   # STREAM=1 adds a stream check, MODEL=<id> picks the model
   ```
