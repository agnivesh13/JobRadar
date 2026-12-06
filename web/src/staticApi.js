// The public site's data when it is hosted as static files (Cloudflare Pages):
// `jobradar export` writes /data/jobs.json and /data/jobs/<id>.json, and the
// filters the Go public API applies in SQL are applied here instead. Keep the
// two in step: see publicFilter (internal/api/public.go) and ListJobs
// (internal/store/app.go).

let snapshot

function load() {
  snapshot ??= fetch('/data/jobs.json', { cache: 'no-cache' })
    .then((r) => {
      if (!r.ok) throw new Error('Could not load the job list. Try again in a minute.')
      return r.json()
    })
    .catch((e) => { snapshot = undefined; throw e })
  return snapshot
}

const lower = (s) => (s || '').toLowerCase()

function matches(j, f, since) {
  if (f.tab === 'stated' && j.salary_state !== 'above') return false
  if (f.tab === 'unknown' && j.salary_state !== 'unknown') return false
  const q = lower(f.q).trim()
  if (q && !lower(j.title).includes(q) && !lower(j.company).includes(q)) return false
  const loc = lower(f.location).trim()
  if (loc && !lower(j.location).includes(loc)) return false
  if (f.experience && j.experience !== f.experience) return false
  if (f.role && !j.roles.includes(f.role)) return false
  if (since && new Date(j.first_seen_at).getTime() < since) return false
  return true
}

const newest = (a, b) => b.first_seen_at.localeCompare(a.first_seen_at) || b.id - a.id
const bySalary = (a, b) => (b.salary_max ?? -1) - (a.salary_max ?? -1) || b.id - a.id

export const staticApi = {
  async stats() {
    const s = await load()
    return { stats: s.stats, generated_at: s.generated_at }
  },
  async jobs(f) {
    const s = await load()
    const days = Number(f.days) || 0
    const since = days > 0 ? Date.now() - days * 864e5 : 0
    const all = s.jobs.filter((j) => matches(j, f, since)).sort(f.sort === 'salary' ? bySalary : newest)
    const offset = Number(f.offset) || 0
    return { jobs: all.slice(offset, offset + (Number(f.limit) || 50)), total: all.length }
  },
  async activity() {
    return (await load()).activity || { now: [], recent: [] }
  },
  async job(id) {
    const r = await fetch(`/data/jobs/${encodeURIComponent(id)}.json`, { cache: 'no-cache' })
    // Pages answers an unknown path with the site's index page, not a 404.
    if (!r.ok || !(r.headers.get('content-type') || '').includes('json')) throw new Error('not listed')
    return r.json()
  },
}
