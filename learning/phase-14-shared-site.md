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

## Follow-up: error sweep (1 Dec 2026)

Errors from the logs and `crawl_events`, and what was done:

1. **"renderer is not running" while it was running (GIVA, 12 companies).** `Queue.HasWorkers` counted only workers waiting for work. A busy renderer (10 to 30 seconds a page) has none, so pages arriving meanwhile were not rendered. It now also counts unacknowledged messages (`NumAckPending`).
2. **Shopify sandbox links (GIVA).** `/web-pixels@.../sandbox/...` frames copy the page path, so a careers page seemed to link to more careers pages, each a 25-second render. `/web-pixels@` and `/wpm@` paths are no longer followed.
3. **One robots.txt failure dropped a whole site (Aditya Birla Capital, 36 pages).** A failed robots.txt was cached for 10 minutes, but the retry came after 1, so all 5 attempts hit the cached failure. The cache is now 2 minutes, and the retry waits until it expires.
4. **robots.txt Crawl-delay ignored (Equinix: Crawl-delay 5, sent 60 a minute).** The delay is now read from robots.txt (capped at 60 s) and passed into the shared limiter's slot reservation. Pushing the next slot back after each request did not work, because queued workers had already reserved one-second slots. Measured after the fix: 12 a minute.
5. **Empty HTTP 202 (Equinix, behind CloudFront).** This is an AWS WAF bot check, and it is now treated as "site refused the crawler", like a 403 (manual if it is the careers page itself). We do not solve challenges.
6. **Boards that no longer exist (Klaviyo, Thoughtworks, Cedar: feed 404 for 1 to 2 weeks, 132 jobs still open).** When a board's feed answers 404 and no open job has been seen for 3 days, the company becomes manual with the reason, and its jobs are closed (`store.retireGoneBoard`). A single 404 changes nothing. All three were retired.
7. **Application forms followed (Wise `/Workflow?vacancyId=`, JSON).** Paths with an `apply` or `workflow` segment are no longer followed.

Left as they are: individual Workday 403s and Standard Chartered/MSCI pages without job data inside otherwise healthy crawls; Microsoft/Qualcomm 429s (backed off as designed).

Open: Search Atlas's careers URL had been replaced by a Teamtailor recruiter dashboard link (its real site is careers.searchatlas.com). ICICI Bank and CoinSwitch returned 0 jobs on their last crawl (nothing was closed: the drop guard held). All three need a check.

## Follow-up: second error sweep (2 to 3 Dec 2026)

1. **Workday 429 storm (270 pages dead-lettered).** Every Workday company has its own host, so ~95 tenants each got a one-request-a-second lane: dozens of requests a second to the same servers.
   - Lanes are now keyed per platform cluster (`crawl.LimitKey`: `barclays.wd3.myworkdayjobs.com` -> `wd3.myworkdayjobs.com`).
   - Even so, Workday's Cloudflare kept answering the crawler with `429` and `cf-mitigated: challenge`. That is a bot challenge aimed at the client (another client from the same machine got 200), and it began after the 2 Dec bursts.
   - We do not try to pass challenges or disguise the client. A challenge now rests its lane for 30 minutes (`challengeBackoff`) instead of the 30-second Retry-After default, which had kept sending ~30 requests a minute.
   - The cause of a robots.txt failure is now part of its error ("bot challenge (http 429)").
2. **One slow lane stalled every worker.** A worker waiting for a slot holds a message. With Equinix's Crawl-delay of 5 and ~200 of its pages queued, all 12 workers slept in that lane and the crawler ran at 12 requests a minute.
   - The fetcher's limiter now refuses to book a slot more than 15 s ahead (`store.Limiter.MaxAhead`, a single conditional SQL statement). The worker then puts a copy of the task at the back of the queue and acks the original (`crawl.BusyError`, `FetchTask.Deferrals`).
   - This is not a retry, so it never moves a task towards the dead letter. A lane resting after a challenge, and a cached robots.txt challenge, defer the same way.
3. **Bot check on job pages only (Equinix).** Its careers page loaded but 170 of 178 job pages returned the empty-202 check. A bot check or firewall page at any depth now marks the company manual (`pipeline.IsBotCheck`); a plain 403 on one sub-page still does not.
4. **Firewall page with status 200 (ICICI Bank).** "This page can't be displayed. Contact support ... incident ID" came back for robots.txt and job pages. Small pages with that wording are now refusals (`pipeline.IsBlockPage`, with a fixture). ICICI was set to manual by hand, because its home page itself loads, and its 6 stale jobs were closed.
5. **Careers URL replaced by a recruiter dashboard (Search Atlas).** The "careers hosted elsewhere" detector took `app.teamtailor.com/companies/.../dashboard`, a staff login link on the careers page. App hosts and dashboard/login/admin paths are now skipped. Restored: 13 jobs.
6. **Same posting stored twice (108 rows, 65 companies).** A posting whose title or location changed (Samsara's "Data Engineer" became "Senior Data Engineer") got a new fingerprint and a second row, while the old title stayed listed.
   - `UpsertJob` now first moves the existing row with the same company and URL to the new fingerprint.
   - The 108 stale copies were closed; none was in the tracker.

## Follow-up: India GCCs and a jammed queue (3 Dec 2026)

- **Added:** 12 India GCC boards (see skipped-companies.md, "India GCCs"). Infineon was added to the Eightfold hosts, and Lowe's India and ABB to the Phenom hosts. Within minutes Texas Instruments had 10 matches, ABB 3, and Infineon, KPMG and Lowe's 2 each.
- **DNS blip:** at 12:24–12:25 UTC Docker's resolver answered "no such host" for real Workday hosts. It came from this machine's network, not the sites, and the robots.txt retry covered it.
- **Jammed queue:**
  - Problem: tasks for a lane resting 30 minutes after a bot challenge were re-queued every 2 seconds (about 200,000 messages). The 440 of them counted as backlog, so the scheduler started no other crawl and no page was fetched for minutes.
  - Fix: a rest longer than 2 minutes (`fetchMaxPark`) now gives the page up for this crawl ("not fetched: ..."), through the normal failure path. The crawl closes and the company is tried again later.
  - Known side effect: a crawl that loses only some of its pages this way gives the unread jobs a miss, and two misses close them. That was already true of any partial failure.
- **"Waiting", not "error".** Pages given up on a resting lane ("not fetched: ... rate limit busy for 9m19s") sent no request, yet the Live screen showed them in red and counted them as errors. They now have the outcome "waiting": grey, and not counted (`failOutcome`). The scheduler's own back-off (15 minutes doubling, per failed company) spaces out retries of the Workday companies while the challenge lasts.

## DNS outages no longer dead-letter pages (3 Dec 2026)

This machine lost DNS twice on 3 Dec, for about ten minutes each time. Every
page in flight failed with `dial tcp: lookup …`. Each failure counted as an
attempt, so five retries over eight minutes used the attempts up and the pages
went to the dead-letter queue. Scripbox and SpruceID lost theirs this way.

How it works now: when a request fails with a DNS error, the client looks up a
few well-known names through our own resolver (no site is contacted). The
answer is cached for 15 s.

- If nothing resolves, our network is down, not the site. The client returns
  `BusyError{Domain: "network"}`. The fetcher holds the task for 30 s and puts
  it back on the queue without counting an attempt.
- If only the site's name fails, the error stays a normal retry, so a domain
  that no longer exists still gives up after five attempts.

Code: `internal/crawl/netcheck.go`, with tests in `netcheck_test.go`.

## Student site on Cloudflare Pages (6 Dec 2026)

Oracle's sign-up kept failing at its final fraud check, so the plan for a
server fell through. I didn't want students depending on my laptop being on,
but the crawler still needs a machine running all the time.

The way round it was to separate the student site from the crawler. The
public site only ever reads, so it can be plain files:

- `jobradar export DIR` writes `jobs.json` (every listed job, no description)
  and `jobs/<id>.json` (one job with its description). The files hold the same
  `PublicJob` fields as the `public` service, so nothing personal leaks.
- The role filter's Postgres regexes are applied at export time and stored as
  a `roles` list on each job.
- A build with `VITE_STATIC=1` reads these files instead of calling the API,
  and filters and pages the jobs in the browser (`web/src/staticApi.js`). This
  build leaves the admin screens out of the bundle.
- The `pages` service (Compose profile `pages`) exports every two hours and
  uploads with wrangler only when the content hash changed. The hash ignores
  the timestamp. Cloudflare's free plan allows 500 uploads a month.

Checks:

- 554 jobs exported, and the counts per role and for "hyderabad" are the same
  as the live public API's.
- Running the export twice with no new jobs gave the same hash.

One detail: when a file doesn't exist, Pages serves the site's `index.html`
with status 200 instead of a 404. So the detail view checks the content type
before parsing the job.

## Workday: back off harder, test with one company, then slow start (6 Dec 2026)

The numbers showed this wasn't a speed problem:

- On 5 Dec, wd12 served 2,027 pages in an afternoon without a challenge.
- On wd1, wd3 and wd5, the first request after each 30-minute rest was
  challenged again. A test from Node.js got the same 429 challenge, so the
  block is on this IP for those clusters, not on the Go client.
- 89 of the 101 active Workday companies sit on those three clusters.

We can't get round the block (no proxies, no other User-Agent, no solving), so
the scheduler now just stops knocking and finds out cheaply when the block
lifts:

1. **Doubling rests.** `Limiter.Rest` counts challenges in a row per lane
   (`domain_slots.strikes`): 30 min, 1 h, 2 h, and so on up to 12 h. A
   challenge that arrives while the lane is already resting doesn't count.
2. **Hold, don't fail.** `pipeline.LaneGate` in the scheduler leader
   postpones companies on a resting lane (`companies.not_before`) with a grey
   "waiting: …" note, instead of starting crawls that can only fail. A pending
   "Crawl" click is dropped as well, because it would only collect another
   challenge.
3. **One probe.** When a rest ends, one company tests the lane and the others
   wait `ProbeWait` (10 min). If the probe gets through, `Limiter.Recovered`
   clears the record; if it's challenged, the next rest is twice as long.
4. **Slow start.** For an hour after recovering, a lane is spaced at least 3 s
   between requests, so the backlog doesn't trip it again.

I checked the rest SQL on a throwaway lane: 30, 30 again (overlapping
challenge), 60, 120, then cleared by one success.

## Laptop speed-ups, Zoho Recruit, crawl activity panel (6 Dec 2026)

- **Where the time goes:** with 20 CPUs, every service sat near 0% CPU.
  Crawling is bounded by waiting on sites and the per-domain limit, not by
  computing. The workers that do the waiting got more slots:
  - fetch concurrency 4 → 12 per container
  - extract concurrency 2 → 4
  - renderer tabs 2 → 4 (memory limit 2 GB)
  - fetch backlog 300 → 600

  Once the rule is per site rather than global, more slots mean more sites in
  parallel, and politeness doesn't change. Each pool is capped at 12
  connections, and Postgres `max_connections` went up to 200.
- **Catch-up after the laptop is off:** the database already holds the list.
  `DueCompanies` takes the oldest-due first, and the JetStream queue persists
  on disk. The Live screen now shows "Due to crawl" and how long the oldest
  has been waiting.
- **Renderer hog:** Freyr Energy's Zoho Recruit site had all 183 job pages
  rendered every day, about 11 s each, and 2 jobs came out. The careers page
  turned out to carry every job as escaped JSON in `<input id="jobs">`. The
  new `zohorecruit` reader gets 174 jobs from one plain request.
- **Activity panel:** the public site shows companies being crawled now and
  the last 20 finished crawls. It's computed from `companies` each time, so
  nothing builds up. On Pages it's as of the last upload. Because the panel
  changes every round, a snapshot is uploaded every 2 hours (12 a day, well
  under 500 a month).
