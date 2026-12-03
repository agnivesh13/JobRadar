# Skipped companies, and why

Every company from Phases 1 to 13 that JobRadar does not crawl, or crawls without finding postings. Each entry says why and what would let it be tried again. **Last re-checked: 27 Nov 2026.** The check used one request at a time, an honest User-Agent and robots.txt, like the crawler.

Companies marked `manual` carry the same reason in the database (`companies.status_reason`). To retry one, set it to `active` and press "Crawl now"; if the site still refuses, the crawler marks it `manual` again with the error.

## 1. The site refuses the crawler (http 403, 429 or no answer)

The project rule is an honest User-Agent and no ways around a block, so these stay manual until the site lets the crawler in. **Retry:** every few months, as above.

| Company | Seen on 27 Nov 2026 |
| --- | --- |
| Bajaj Finance, L&T Finance, Muthoot Finance, Mahindra Finance, Edelweiss | 403 |
| HDFC Life, ICICI Prudential Life, ICICI Lombard, Tata AIA Life, Allianz | 403 |
| PB Fintech (Policybazaar), CoinDCX, INDmoney, Yubi | 403 |
| AU Small Finance Bank, BNP Paribas, Wells Fargo, Fidelity International | 403 |
| Akamai, Nutanix (Phase 13) | 403 |
| Arcesium | 429 to a single request |
| Yes Bank | no answer (timeout) |
| American Express | its Eightfold API answers with an HTML page |
| J.P. Morgan | "W4S-402: Blocked by WAF4SaaS" on its Oracle host |
| Check Point Software (Phase 13) | 202 with a bot-check page |
| SAP, Uber | 403 (Uber's job API path is also disallowed by robots.txt) |

## 2. Darwinbox refuses the crawler

Darwinbox answers 403 to a client that says it is a crawler (Phase 8). MobiKwik was retried with a real crawl on 27 Nov 2026 and was refused again. **Retry:** only if Darwinbox changes; the reader is already written.

Cars24, MobiKwik, M2P Fintech, Go Digit, KreditBee, Perfios, Piramal Finance, HFCL, Subex, Airtel.

## 3. robots.txt forbids it

These are never crawled while the rule stands. **Retry:** read the site's robots.txt again; nothing else.

| Company | Rule |
| --- | --- |
| Google | disallows its job results pages |
| Meta | robots.txt says automated collection needs written permission |
| Goldman Sachs | higher.gs.com disallows everything |
| Flipkart | jobs on TurboHire, which allows only Googlebot |
| Walmart | its job search pages and API are disallowed |
| WTW | disallows /jobs/ |
| Aon | its iCIMS site (aon.icims.com) disallows everything |
| Keysight, Spirent (now part of Keysight) | Keysight's iCIMS site disallows everything |
| Fortinet | disallows everything on fortinet.com |
| Palo Alto Networks | disallows its Workday site, /panwexternalcareers/ |
| RocketSDR | careers page needs a login |
| MixRank, Codingal | jobs are on Dover, whose job pages are empty app shells; the data comes only from Dover's /api/, which robots.txt disallows (checked 28 Nov 2026) |

## 4. The job list is built by scripts with no public data to read

The page loads, but the postings come from scripts with no feed, sitemap or job platform behind them that the crawler could read. **Retry:** check again for a sitemap or platform link (the re-check script looks for 23 platforms), or render with the headless browser if the site allows it.

- **Banks:** HDFC Bank, Axis Bank, Bandhan, RBL, IndusInd (careers page moved), NatWest, Deutsche Bank, ANZ, Charles Schwab
- **Fintech:** BharatPe, Acko, Angel One, Jar, OneCard, BillDesk
- **NBFCs:** Poonawalla, Shriram Finance, HDB Financial
- **Insurance:** SBI Life, Axis Max Life, Bajaj Allianz, Liberty Mutual, Principal, Zurich
- **Data and payments:** CRISIL, FactSet, Paysafe, Euronet
- **Trading:** Quadeye, AlphaGrep

## 5. On a job platform the crawler cannot read yet

**Retry:** write a reader for the platform. The ones that would help most come first.

| Platform | Companies | What is needed |
| --- | --- | --- |
| BrassRing | UBS | Paging needs a session cookie; probably stays manual |
| Avature | Macquarie | A reader for its job pages |
| Older SuccessFactors (career10) | Radisys | A reader for that layout |

## 6. Not hiring through job postings

| Company | Why |
| --- | --- |
| State Bank of India | recruits through exam notices; site timed out on 27 Nov 2026 |
| C-DOT (Phase 13) | recruits through notices on cdot.in, no job platform |
| Eternal (Zomato, Blinkit) | "applications through employee referrals" only |

## 7. Crawled, but no postings found

These stay `active` and are retried on every crawl. Most have no openings right now, or show their list only through scripts.

- **Workday career sites with no India openings:**
  - Salesforce (Heroku, Datorama)
  - LSEG (Microsoft Partnership)
  - Nasdaq (eVestment)
  - Truist (AFCO)
  - Mastercard (RYC)
  - Franklin Templeton (both sites)
  - Equifax (Campus)
  - Calix (ExternalInternational)
- **Job boards with nothing open:** Kustomer (Ashby), Fi Money (its Lever board is empty), Smallcase (PyjamaHR, 0 jobs on 28 Nov 2026).
- **Site crawls that found no job links:**
  - Startups: Urban Company, Juspay, Zerodha, Chargebee, Boba Bhai, Jump, Adalat AI, Optifye.ai, JohnAIC, Leena AI, Bharat Semi, Drip Capital, Landeed, Rivia.AI, AlgoUniversity, Explorex, OneFin, Olyv, Cosine Robots, GoSats, Green Aero, GIVA, Binks
  - Networking: Equinix, Versa Networks, Barracuda Networks, Tata Communications, Sify, STL (its careers page is a 404)
- **Greenjoules:** answered normally on 27 Nov 2026 and was set back to `active` to retry.
- **FrontPage:** careers page is a 404.

## 8. Never added: no website found or no way in

| Company | Why |
| --- | --- |
| Postman | careers page links to no job platform the re-check knows |
| LinkedIn | banned by the project's crawling rules |

## Back in after a fix

- **A10 Networks, Ribbon Communications** (28 Nov 2026): their Workday job API answers 422, so the crawler now reads the site's sitemap and each job's public page instead. A10 has 36 jobs and Ribbon has 8.
- **Kodo, Smallcase** (28 Nov 2026): new PyjamaHR reader. Kodo has 17 jobs (3 matches); Smallcase has none open.
- **Federal Bank** (28 Nov 2026): new Zappyhire reader. 9 jobs open for applications.

## Removed as wrong or duplicate

- 39 extra Workday sites in Phase 12 (Morningstar, Sun Life, Franklin Templeton, Allstate, FIS, Fiserv).
- In Phase 13:
  - 44 Equinix recruitment-agency sites, and Marvell's "Scout" site.
  - AetherGrid, which discovery had added from a GitHub design note.
- "Uber" on SmartRecruiters (Phase 10), which was someone's test account.

## India GCCs (3 Dec 2026)

Added and crawling:
- **Oracle Recruiting:**
  - Texas Instruments (`edbz.fa.us2/CX`, 112 in India)
  - KPMG India (`ejgk.fa.em2/CX_3`, 518, and `CX_3001`, 17)
  - DTCC (`ebxr.fa.us2/CX_1`, 86)
- **Eightfold:** Infineon (`infineon.eightfold.ai`)
- **Phenom:** Lowe's India (`talent.lowes.com/in/en`, 39) and ABB (`careers.abb/global/en`)
- **Workday:** AstraZeneca, Philips, Workday, PwC (Acceleration Centers), National Australia Bank. These boards were checked live before the block below; their crawls wait for it to lift.

Waiting for Workday's bot challenge to lift. Workday answers `429` with `cf-mitigated: challenge` to our address since 2 Dec. These boards are guessed and **not yet checked**; check each with one request before adding:

| Company | Guessed board |
|---|---|
| Vanguard | `vanguard.wd5/vanguard/vanguard_external` |
| TIAA | `tiaa.wd1/tiaa/Search` |
| UnitedHealth Group (Optum) | `uhg.wd1/uhg/External` |
| Evernorth (Cigna) | `cigna.wd5/cigna/cignacareers` |
| Carelon (Elevance) | `elevancehealth.wd1/elevancehealth/ANT` |
| Novartis | `novartis.wd3/novartis/Novartis_Careers` |
| Eli Lilly | `lilly.wd5/lilly/LLY` |
| Sanofi | `sanofi.wd3/sanofi/SanofiCareers` |
| Amgen | `amgen.wd1/amgen/Careers` |
| Bristol Myers Squibb | `bristolmyerssquibb.wd5/bristolmyerssquibb/BMS` |
| Medtronic | `medtronic.wd1/medtronic/MedtronicCareers` |
| Zoetis | `zoetis.wd5/zoetis/zoetis` |
| Stryker | `stryker.wd1/stryker/StrykerCareers` |
| GE HealthCare | `gehc.wd5/gehc/GEHC_ExternalSite` |
| Target | `target.wd5/target/targetcareers` |
| Nike | `nike.wd1/nike/nke` |
| Warner Bros. Discovery | `warnerbros.wd5/warnerbros/global` |
| Electronic Arts | `ea.wd1/ea/EA_External_Career_Site` |
| Micron | `micron.wd1/micron/External` |
| Analog Devices | `analogdevices.wd1/analogdevices/External` |
| Cadence | `cadence.wd1/cadence/External_Careers` |
| Western Digital | `wdc.wd1/wdc/WD` |
| Dell | `dell.wd1/dell/External` |
| HP | `hp.wd5/hp/ExternalCareerSite` |
| Shell | `shell.wd3/shell/ShellCareers` |
| Caterpillar | `cat.wd5/cat/CaterpillarCareers` |
| John Deere | `johndeere.wd5/johndeere/JohnDeere` |
| Boeing | `boeing.wd1/boeing/EXTERNAL_CAREERS` |
| Airbus | `ag.wd3/ag/Airbus` |
| Carrier | `carrier.wd5/carrier/jobs` |
| Otis | `otis.wd5/otis/REC_Ext_Gateway` |
| KLA | `kla.wd1/kla/Search` |
| Applied Materials | `amat.wd1/amat/External` |
| ICE | `ice.wd1/ice/ICE` |
| McDonald's | `mcdonalds.wd5/mcdonalds/mcdonaldscareers` |
| Providence | `providence.wd5/providence/IJP` |
| Ralph Lauren | `ralphlauren.wd5/ralphlauren/RalphLauren` |
| Accenture | `accenture.wd103/accenturecareers` (seen on its site) |
| NXP | site name not `careers` (answered 422) |

Not added:
- **Citizens Financial Group (CFG):** its Oracle site (`hcgn.fa.us2/CX_1`) lists only US jobs (446, no India location). No India hiring site was found on its careers pages.
- **Refused the crawler (403 or bot check):** Uber, Tesco, Schneider Electric, Rolls-Royce. SAP was already known for its Cloudflare challenge page.
- **On platforms without a reader:**
  - Synopsys (Avature)
  - Arm (iCIMS)
  - EY (SuccessFactors)
  - Lam Research (SuccessFactors and Eightfold app)
  - Deloitte USI, Siemens and Bosch: no public board found on their careers pages
- **No board found:** Goldman Sachs (`higher.gs.com`, an app with no public board found) and Mercedes-Benz R&D India.
