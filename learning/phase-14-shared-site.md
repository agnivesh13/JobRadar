# Phase 14: a shared site for other students

Goal: share JobRadar with the placement department so other students can use it, while the full app (settings, resume, tracker, company admin, live view) stays mine.

## What was built

- **A `public` service** (`jobradar public`, compose service `public`, host port 8081 locally).
  - It shares the binary and the web build with `api`, but registers only five routes: `/healthz`, `/api/config`, `/api/stats`, `/api/jobs` and `/api/jobs/{id}`.
  - Every other `/api/` path answers 404, and every method other than GET or HEAD answers 405 before routing.
- **Three layers stop writes:**
  1. The method guard refuses anything but GET or HEAD.
  2. The routes that write simply don't exist on this service.
  3. The database pool is opened with `default_transaction_read_only=on` (`store.OpenReadOnly`), so Postgres itself rejects INSERT, UPDATE, DELETE and CREATE. This was checked against the live database: a `DELETE ... WHERE false` fails with SQLSTATE 25006.
- **No personal fields leave the server.**
  - The handlers return a separate `PublicJob` struct, not `store.JobRow`, so fit score, fit reason (it names skills from my resume), my application status, pay tier and company id can't be sent by accident when JobRow gains a field.
  - A test marshals one and checks for those keys.
- **What it lists:** my matched set (fresher and intern tech roles in India, as my filters define them), with salary tabs, filters for role family, level, city and date, and sorting by newest or salary.
  - Job detail is served only for listed jobs (`store.GetListedJob`); anything else is 404.
  - The query is clipped to 100 characters and pages to 100 rows.
- **Role families** (`store.RoleFamilies`): Postgres regular expressions over the title for software/web/cloud, data/AI/ML and networking/security, with word boundaries (`\m...\M`). The admin Jobs screen has the same filter. On the live data: 260, 143 and 45 jobs.
- **Web:**
  - `main.jsx` asks `/api/config` and loads either the admin `App` or `Public.jsx`, each as its own chunk.
  - The public view is a list of cards that works on a phone. It has Save / Applied / Not for me buttons and a "My list" tab, all kept in the student's own `localStorage` with a small snapshot of each job, so nothing is stored on the server and no accounts are needed.
  - Storage access is wrapped in try/catch for private windows.
  - A footer says it is a student project, not an official listing, and to check the company page before applying.
- **Production files:**
  - `deploy/docker-compose.prod.yml` adds `cloudflared` (Cloudflare Tunnel, outbound only; every port stays bound to 127.0.0.1).
  - `scripts/deploy.sh`, `backup.sh` (nightly, 7 days, owner-only folder because dumps hold the resume) and `restore.sh`.
  - `.github/workflows/ci.yml` runs vet, tests and the web build on every push and PR, and deploys `main` over SSH once `DEPLOY_HOST` is set.
  - The step-by-step guide is `deploy/DEPLOY.md`.

## Problems and decisions

1. **Single-user app, many users.** Per-student accounts and matching would be a large change. Instead the public site lists the admin's matched set without the personal scoring, and students keep their own marks in the browser. This is enough for a shared listing, and the server stores nothing about them.
2. **Login for the whole batch.** Cloudflare Access is free for 50 users, which is too few for a batch, and job postings are public anyway. So the student site has no login, and only the admin site sits behind Access (my email).
3. **Two-level subdomain.** Cloudflare's free certificate covers `*.agnivesh.dev` only, so `admin.jobradar.agnivesh.dev` would get no certificate. The admin host is `jobradar-admin.agnivesh.dev` instead.
4. **Free database hosting is too small.** The database is 2.9 GB, while free Postgres services allow about 0.5 GB. So everything runs on one Oracle Always Free A1 VM (4 ARM cores, 24 GB). All images are multi-arch, including the renderer (Alpine's chromium).
5. **Counting.** The "All jobs" tab count comes from stats (matched, salary not below the floor), while the list itself also shows matched jobs below the floor, so the two can differ by a few (565 against 566). Left as it is: the same is true of the admin screen.

## Verification

- `go test ./...` passes, including the new `internal/api/public_test.go`:
  - private routes give 404
  - writes give 405
  - no personal keys in `PublicJob`
  - the filter forces `status=any`, refuses `sort=fit` and caps the limit
- Live on the local stack:
  - every write method gives 405 and every admin path gives 404
  - Postgres rejected writes on the read-only pool
  - an unmatched job id gives 404
  - the admin app (8080) still returns fit scores and settings
- In Chrome: the list, saving a job, My list and the detail panel all work.
