# Phase 13: computer networking companies

**Goal:** add networking, telecom and network-security companies with Indian offices, count networking roles as matches, and re-check every company skipped since Phase 1.
**Done when:** each company is crawled, or skipped with a reason in [skipped-companies.md](skipped-companies.md).

## Result (27 Nov 2026)

52 companies were checked (46 by name, plus retries by domain). Open jobs and matches right after the first crawls:

| Group | Crawled (open jobs / matches) | Skipped (why) |
| --- | --- | --- |
| Network equipment | HPE incl. Juniper (259 / 18), Extreme (70 / 3), Arista (24 / 3), Infoblox (18 / 2), Gigamon via Jobvite (23), Ciena (12), Netgear (52 / 2), CommScope (24), Calix (13) | A10 (Workday API 422); Versa, Barracuda (no job links found) |
| Telecom and 5G | Jio Platforms (183 / 30), Ericsson (98 / 14), Nokia (125 / 3), Viavi (159 / 3), Mavenir (16 / 1), Tejas (11 / 1), Amdocs (7 / 1), Parallel Wireless (56), Rakuten Symphony (33) | Airtel, HFCL, Subex (Darwinbox 403); Ribbon (Workday API 422); Radisys (older SuccessFactors); Tata Communications, STL, Sify (no job links found); C-DOT (notices only) |
| Network security and edge | F5 (56), Aviatrix (18), Aryaka via Jobvite (10 / 1) | Palo Alto Networks, Fortinet, Keysight/Spirent (robots.txt); Akamai, Nutanix (403); Check Point (bot-check page) |
| Chips, storage, data centres | Broadcom (352 / 2), Intel (88 / 5), Marvell (50 / 6), NetApp (68 / 3) | Equinix (no job links found) |

Cisco, Qualcomm, Nvidia, Cloudflare, Zscaler, Netskope, Fastly and Kong were already in the list.

## What was built

- **Matching:** the default title keywords gain "network", "networking", "noc", "network security", "security analyst" and "soc analyst". The same six were added to the saved settings with a PUT of the settings object; the resume and every other field were checked unchanged afterwards.
- **Skills:** the fit score's skill list gains networking terms (TCP/IP, BGP, OSPF, MPLS, VLAN/VXLAN, SDN, DNS, DHCP, firewalls, VPN, load balancing, CCNA, Wireshark, sockets, DPDK, eBPF, 5G, LTE, Wi-Fi), with a test.
- **Eightfold reader, three more hosts** (each checked live, with a fixture and a test):
  - Ericsson (`jobs.ericsson.com`, PCSX API)
  - Amdocs (`jobs.amdocs.com`, PCSX)
  - NetApp (`netapp.eightfold.ai`), where PCSX answers "not enabled" but the older `/api/apply/v2` API works
- **Nokia** needed no code: its Oracle Recruiting Cloud host (`fa-evmr-saasfaprod1.fa.ocs.oraclecloud.com`, site `CX_1`) fits the existing reader.
- **Skipped-company list:** [skipped-companies.md](skipped-companies.md), and a reason on every `manual` company in the database. It came from a re-check script that, for each company, reads robots.txt, fetches the careers page once (one request at a time) and looks for links to 23 job platforms.

## Problems I hit and how I solved them

### 1. Jobs kept appearing for removed companies
- **Seen:** 649 open jobs belonged to removed companies, 640 of them from the Workday sites removed in Phase 12.
- **Cause:** removing a company closes its jobs, but a crawl already in flight kept saving postings afterwards, and the upsert also reopened closed ones.
- **Fix:** the upsert only inserts or reopens when the company is not removed (`INSERT ... SELECT ... WHERE EXISTS`). It was checked against the live database in a rolled-back transaction, and the leaked rows were closed (709 by then).

### 2. Name searches failed for big companies
- **Seen:** Juniper, HPE, Nokia, Ericsson, Akamai, Airtel, Jio, NetApp, Amdocs, Keysight and others answered "could not find a website".
- **Fix:** retried by domain, then by scanning careers pages for platform links.
  - Juniper's page now leads to HPE's Workday site, so the HPE entry covers it.
  - The scan found Nokia on Oracle, Ericsson, Amdocs and NetApp on Eightfold, and Rakuten Symphony on Workday.

### 3. Wrong matches
- **Fortinet** resolved to fortinet.ai and **C-DOT** to cdot.ai; neither was saved.
- **Palo Alto Networks** resolved to its events site.
- **Rakuten** resolved to the Rakuten Rewards Workday site. It was re-pointed to the RakutenSymphony site.
- **Equinix** came with 45 recruitment-agency Workday sites, and its main entry pointed at one of them. All 44 extra sites were removed and Equinix became a site crawl.

### 4. Duplicate career sites
- **Seen:** HPE's WFMathpe and ACJobSite sites repeated about 85% of the main site's postings, and Mavenir's second site repeated all of them.
- **Fix:** all three were removed, along with Marvell's "Scout" site. Calix's second site has different postings and stays.

### 5. Two Workday sites refuse the job API
- **Seen:** A10 Networks and Ribbon answer 422 to the job API, even with an empty search.
- **Fixed afterwards (28 Nov 2026): a Workday sitemap fallback.** A live check showed both tenants refuse the per-job detail API too (422), while the sitemap and each job's public page answer 200, and the public page carries a schema.org JobPosting.
  - When the first list page of a Workday crawl gets 422, the crawl reads `https://{host}/{site}/siteMap.xml` as its list instead. Each job is then read from its public page with the existing JSON-LD parser (`boards.WorkdaySitemapFallback`, `boards.ListFallback`, `pipeline.workdayPage`).
  - The sitemap's job URLs have the same form as the URLs the job API gives, so a job is recognised whichever way it was read.
  - **Problem hit:** the first live crawl saved no jobs. Every job page came back as 117 bytes of JSON, `{"widget":"redirect",...}`. Workday picks the format from the Accept header, and the crawler asks for JSON first (needed for the job APIs). **Fix:** `crawl.Client.FetchHTML` asks for HTML only, and the fetcher uses it for Workday job pages.
  - **Result:** A10 Networks has 36 jobs (3 in India) and Ribbon has 8 (1 in India); neither has a match yet. Both are active again. The sitemap has no country filter, so every job costs one request.

### 6. Darwinbox still refuses the crawler
- **Seen:** MobiKwik's Darwinbox page answered my single check, so it was retried with a real crawl.
- **Result:** the crawler got 403 again and marked it manual. Airtel, HFCL and Subex, which are new on Darwinbox, were refused too.

### 7. Junk from discovery
- **Seen:** AetherGrid's careers URL was a GitHub design note.
- **Fix:** removed. Greenjoules, manual since a 403, now answers and was set back to active.

## What is still open

1. Readers for PyjamaHR, Dover and Zappyhire (the Workday sitemap fallback is done). See [skipped-companies.md](skipped-companies.md), section 5.
2. About 40 companies on site crawls return no postings. Most build their job lists with scripts.
