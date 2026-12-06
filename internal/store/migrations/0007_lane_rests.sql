-- Bot-challenge rests (6 Dec 2026). A rate-limit lane (a domain, or one
-- Workday cluster) that is challenged again and again rests longer each
-- time; when a rest ends one company probes the lane before the others are
-- crawled; for an hour after it recovers the lane runs slower.
ALTER TABLE domain_slots
    ADD COLUMN strikes      int NOT NULL DEFAULT 0, -- challenges in a row
    ADD COLUMN rest_until   timestamptz,
    ADD COLUMN recovered_at timestamptz;

-- The scheduler postpones a company whose lane is resting, without counting
-- it as a failure.
ALTER TABLE companies ADD COLUMN not_before timestamptz;
