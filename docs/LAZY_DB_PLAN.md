# Zero-idle plan: stop bots from waking Postgres

**Goal:** Neon consumes **0 CU-hours when nobody is using the app**, even though
bots wake Cloud Run around the clock. No Cloudflare, no paid tier, no DNS
surgery on the domain the App Store app depends on.

**Status:** Phases 1–2 **BUILT + DEPLOYED** 2026-08-07 (revision
`vihi-app-00015-jmk`, 13 services). Phase 3 verification in progress.

> ⚠️ **Deployed via `make deploy MODE=compile`, not from GHCR images**, because
> GitHub Actions was in a **major outage** that day (incident 2026-08-06T15:22Z —
> webhook triggers throttled, so none of the 13 pushed tags built). All commits
> and tags ARE pushed. **`services.lock.json` still pins the pre-change tags and
> does not describe what is running** — when Actions recovers, re-push the tags,
> let the images build, then `lockfile_update.py --write` and redeploy in
> assembly mode so the lockfile matches reality again.
>
> Diagnosis trap worth remembering: `gh run list --limit 1` returns the newest
> run *that exists* — the previous tag's — so `gh run watch` reported **success**
> for builds that never started. Assert the run's tag matches the one you pushed.

---

## The measurement that motivates this

| finding | evidence |
|---|---|
| **~100% of prod traffic is bots.** No real users. | Every `*.v1.*` RPC in a 3-day sweep (29 calls) was my own smoke test on 08-05. `admin.vihi.now` gets `vuln_scanner/3.1.0`, `/wp-json/gravitysmtp/…`; `api.vihi.now` gets `/licensor.js`, `CMS-Checker`. |
| **Wake *count* is the cost driver, not request volume.** | 08-04: 34.1 req/h → 75% container duty. 08-06: 9.8 req/h → 59%. 3.5× less traffic bought 16pt. Each wake costs a fixed ~15 min container + ~5 min Neon. |
| Neon now tracks container uptime exactly. | Measured 73% duty over 44h = 4.36 CU-hr/day ≈ **133 CU-hr/mo vs a 100 tier**. The poller tail is gone (that was the nudge + 60-min ceiling); there is nothing left to tune there. |
| **Cloud Run itself is already free** at this volume. | `cpu-throttling=true` = request-based billing, so idle container time is not billed; ~1k req/day is far inside the free tier. **Neon is the entire bill.** |

## Root cause

A bot hitting `/wp-admin` costs 20 minutes of database time because **container
boot opens Postgres connections before anyone has asked for data**:

1. **~9 services call `sqlx.Connect` / `pgxpool` + an explicit `Ping` at startup.**
   `sqlx.Connect` is `Open` **+ `Ping`** — it dials immediately.
   (`vihi-booking`, `vihi-content`, `vihi-feed`, `vihi-interaction`, `vihi-admin`,
   `vihi-localization`, … and `vihi-link-service` via `pgxpool` + `pool.Ping`.)
2. **user-service runs a deletion sweep at boot** —
   `cmd/server/main.go:357` fires `ProcessDueAccountDeletionJobs` in a goroutine
   immediately. A guaranteed query on every single container start.
3. **Outbox dispatchers poll ~250 ms after boot** — the adaptive backoff starts at
   the base interval, so the first `dispatchOnce` lands before any request does.

The Cloud Run probe chain is *already* clean and is **not** part of this
(`/healthz` → gateway `/ready` → backend `/health`, no DB). Backend `/ready`
handlers do ping the DB, but nothing in Cloud Run calls them — leave them alone,
they are the debugging escape hatch.

## The principle

> **Nothing may open a Postgres connection until a request actually needs data.**

A bot then wakes Cloud Run (free) and Neon never learns the container existed.

---

## Phase 1 — Lazy connections

- Replace `sqlx.Connect(driver, dsn)` → `sqlx.Open(driver, dsn)` and delete the
  startup `db.Ping()` / `db.PingContext()`. Go's `database/sql` pool is lazy by
  design; the first real query dials.
- `vihi-link-service`: `pgxpool` — set `MinConns=0` and drop `pool.Ping(ctx)` at
  `cmd/server/main.go:46` and `:177`. (`pgxpool.New` is already lazy; the Ping is
  what forces the dial.)
- Keep every `/ready` DB check exactly as-is.

**Trade:** loses fail-fast on a bad DSN — a wrong password now surfaces on the
first query instead of at boot. Acceptable because the `vihi-migrate` Cloud Run
job already proves connectivity **before** traffic shifts, so a broken DSN still
fails the deploy rather than reaching users.

## Phase 2 — No boot-time queries

- **user-service**: delete the immediate `ProcessDueAccountDeletionJobs` call at
  boot. This is safe *because* the daily `vihi-account-deletion-daily` Cloud
  Scheduler job (`17 2 * * *` → `/internal/process-deletions`) exists precisely
  to own this obligation — the boot call is now redundant belt-and-braces that
  costs a DB wake on every bot visit.
- **Outbox dispatchers** (interaction, content): do not poll until either the
  in-process nudge fires or the process has already touched the DB. The nudge
  already exists; this just changes the *initial* state from "poll in 250 ms" to
  "sleep until nudged". Orphan rows from a container that died mid-flight drain
  on the next real request that touches the DB.
- **Hourly session/OTP cleanup ticker** (user-service): first tick at +1h already
  outlives the ~15-min container, so it effectively never fires on Cloud Run —
  confirm and leave.
- Audit the remaining boot goroutines for queries: `vihi-feed-service`
  (`main.go:240,264`), `vihi-booking-service` (`:179`), `vihi-verification-service`
  (`:123`), and **feed-ml**'s dependency check (make its first check lazy, not at
  import/boot).

## Phase 3 — Verify

1. Deploy, wait for Neon to report `idle`.
2. `curl https://vihi.now/wp-admin/install.php` — a bot-shaped request. **Assert
   the container booted and Neon stayed `idle`.** This is the whole plan in one
   test.
3. `curl` a real RPC (`ListServiceCategories`) — assert Neon wakes, serves, and
   suspends ~5 min after.
4. Re-measure CU-hr/day over 24–48h with the existing sampler.

**Expected:** bot traffic → 0 CU-hr. Neon awake only while the app is genuinely
used. **$0 when nobody uses it**, which is the actual requirement.

### Phase 3 results (2026-08-07)

✅ **Neon suspends while the container is still alive and serving.** Observed at
22:04 and again at 22:45 — endpoint `idle`, container up and logging. This is the
headline result: under the old behaviour a live container kept Neon awake
permanently (that was the whole tick-era finding), so this alone means the
background loops no longer touch Postgres.

✅ **Bot-shaped requests to a live container do not wake Postgres.**
`/wp-admin/install.php`, `/.env`, `/robots.txt`, `/`, `/terms` all served
(404/404/200/200/200) with `last_active` unmoved.

🐛 **Found and fixed by measurement, not review:** the first run still woke
Postgres at boot **+10 minutes** with no HTTP request in between (boot 21:58:39,
DB woken 22:08:45). Four idle ceilings were 10 minutes — *below* the ~15-minute
container lifetime — so the loop always reached them. Raised to 60 min / 3600 s
in booking v0.0.89, verification v0.0.23, feed-ml v0.0.21. **A ceiling below the
container's life is not a ceiling.** Generalised rule: every interval gating a DB
query must be compared against the container lifetime, not just its ramp rate.

⏳ **Not yet proven: the cold-start path.** The first attempt hit a warm
container, so it did not exercise boot. Bot traffic keeps resetting the
15-minute idle timer, so a genuine cold window is being waited for. Note the
NATS `account deletion fetch failed` burst is **not** a reliable cold-start
signature — it also appears on a warm CPU-throttled container. Confirm a real
boot via `[supervisor] started <proc> (pid N)` lines or a distinct
`run.googleapis.com/instance_id`.

---

## Why this beats the Cloudflare option

| | lazy DB | Cloudflare in front |
|---|---|---|
| Touches DNS/TLS on the live app domain | no | **yes** — must drop the Cloud Run domain mapping, CF Universal SSL takes over the cert |
| Third-party dependency / lock-in | none | adds one (against the stated anti-lock-in position) |
| Covers `api` + `admin` + apex | yes, all of them | only what you proxy |
| Catches bots CF would miss | yes — it never mattered who called | no |
| Deep links (`/s/*`, `/v/*`, `/u/*`) | untouched | need explicit cache-bypass rules |
| Result when idle | **0 CU-hr** | ~68–82 CU-hr/mo (under tier, not zero) |
| Cost | free | free |

Cloudflare hides traffic from the bug. This removes the bug. They compose — CF
can still be added later for bandwidth or DDoS reasons — but it is no longer
needed for cost.

## Risks

- **Orphaned outbox rows** if a container dies between commit and dispatch: they
  wait for the next real request instead of the next boot. Bounded and rare; the
  daily job can be extended to drain them if it ever matters.
- **First real request after idle** pays connection setup (~100–300 ms) on top of
  the existing cold start. Only affects the first user after a quiet spell.
- **A service that queries on a code path I missed** would silently keep waking
  Neon. Phase 3 step 2 is the detector — if Neon wakes on a `/wp-admin` probe,
  something still connects eagerly and the logs will name it.
