import { useCallback, useEffect, useState } from 'react'
import { api as liveApi } from './api'
import { staticApi } from './staticApi'
import { Badge, Button, ErrorNote, LEVELS, formatSalary, inputClass, timeAgo } from './ui'

// The read-only site shared with other students. It is served either by
// `jobradar public`, or as static files on Cloudflare Pages (a build with
// VITE_STATIC=1, reading the snapshot `jobradar export` writes). Nothing here
// writes to a server: a student's saved/applied marks live in their browser.
const STATIC = import.meta.env.VITE_STATIC === '1'
const api = STATIC ? staticApi : liveApi

const TABS = [
  ['all', 'All jobs', 'listed'],
  ['stated', 'Salary stated', 'listed_stated'],
  ['unknown', 'Salary not stated', 'listed_unknown'],
  ['mine', 'My list', null],
]
const ROLES = [
  ['', 'Any role'],
  ['software', 'Software / web / cloud'],
  ['data', 'Data / AI / ML'],
  ['network', 'Networking / security'],
]
const PAGE = 30
const KEY = 'jobradar.marks.v1'

// Marks: { [jobId]: { mark: 'saved' | 'applied' | 'hidden', at, job: {id, title, company, url, location} } }
function readMarks() {
  try { return JSON.parse(localStorage.getItem(KEY) || '{}') || {} } catch { return {} }
}
function writeMarks(m) {
  try { localStorage.setItem(KEY, JSON.stringify(m)) } catch { /* private window: marks last this visit only */ }
}

function useMarks() {
  const [marks, setMarks] = useState(readMarks)
  const setMark = useCallback((job, mark) => {
    setMarks((prev) => {
      const next = { ...prev }
      if (!mark || prev[job.id]?.mark === mark) delete next[job.id]
      else next[job.id] = { mark, at: new Date().toISOString(), job: { id: job.id, title: job.title, company: job.company, url: job.url, location: job.location } }
      writeMarks(next)
      return next
    })
  }, [])
  return [marks, setMark]
}

export default function PublicApp() {
  const [stats, setStats] = useState(null)
  const [updated, setUpdated] = useState(null)
  useEffect(() => { api.stats().then((d) => { setStats(d.stats); setUpdated(d.generated_at || null) }).catch(() => {}) }, [])
  const [marks, setMark] = useMarks()

  return (
    <div className="min-h-screen bg-slate-50 text-slate-800">
      <header className="border-b border-slate-200 bg-white">
        <div className="mx-auto max-w-7xl px-4 py-4">
          <div className="flex flex-wrap items-center gap-x-4 gap-y-1">
            <span className="flex items-center gap-2 text-lg font-semibold text-slate-900">
              <span className="grid h-7 w-7 place-items-center rounded-md bg-indigo-600 text-sm text-white">JR</span>JobRadar
            </span>
            {stats && (
              <span className="text-sm text-slate-500">
                <span className="tabular-nums">{stats.listed}</span> openings from <span className="tabular-nums">{stats.companies}</span> companies
              </span>
            )}
            {updated && <span className="text-sm text-slate-400">updated {timeAgo(updated)}</span>}
          </div>
          <p className="mt-2 text-sm text-slate-600">
            Internships and fresher tech jobs in India, collected daily from company career sites. Apply on the company's own page.
          </p>
        </div>
      </header>
      <div className="mx-auto max-w-7xl px-4 py-5 lg:grid lg:grid-cols-[16rem_minmax(0,1fr)] lg:gap-6">
        <aside className="hidden lg:block">
          {/* Never taller than the window: the list scrolls inside the panel. */}
          <div className="sticky top-4 flex max-h-[calc(100vh-2rem)]"><Activity /></div>
        </aside>
        <main className="min-w-0">
          <details className="mb-4 rounded-lg bg-white px-4 py-3 shadow-sm ring-1 ring-slate-200 lg:hidden">
            <summary className="cursor-pointer text-sm font-medium text-slate-700">Crawl activity</summary>
            <div className="mt-3"><Activity bare /></div>
          </details>
          <Board stats={stats} marks={marks} setMark={setMark} />
        </main>
      </div>
      <footer className="mx-auto max-w-7xl px-4 pb-8 text-xs leading-5 text-slate-500">
        A student project, not an official placement-cell listing. Postings are copied from public career pages and can be out of date:
        always check the company's page before applying. Your saved and applied marks stay in this browser only.
      </footer>
    </div>
  )
}

// What the crawler is doing: companies being crawled, then the last 20
// finished crawls as a timeline, newest first. The list never grows: older
// crawls drop off the end. On the static site it is as of the last upload.
function Activity({ bare = false }) {
  const [data, setData] = useState(null)
  useEffect(() => {
    const load = () => api.activity().then(setData).catch(() => {})
    load()
    if (STATIC) return undefined
    const t = setInterval(load, 30000)
    return () => clearInterval(t)
  }, [])
  const body = (
    <>
      {!bare && <h2 className="shrink-0 text-sm font-semibold text-slate-900">Crawl activity</h2>}
      {!data && <p className="mt-2 text-xs text-slate-400">Loading…</p>}
      {data && (
        <div className={bare ? '' : 'min-h-0 flex-1 overflow-y-auto overscroll-contain pl-1.5 pr-1'}>
        <ol className="relative mt-3 space-y-3 border-l border-slate-200 pl-4">
          {data.now.map((name) => (
            <li key={'now-' + name} className="relative">
              <span className="absolute -left-[1.3rem] top-1.5 h-2.5 w-2.5 animate-pulse rounded-full bg-emerald-500 ring-4 ring-emerald-100" />
              <p className="truncate text-sm font-medium text-slate-900" title={name}>{name}</p>
              <p className="text-xs text-emerald-700">crawling{STATIC ? ' (at last update)' : ' now'}</p>
            </li>
          ))}
          {data.recent.map((r) => (
            <li key={r.company + r.at} className="relative">
              <span className="absolute -left-[1.2rem] top-1.5 h-2 w-2 rounded-full bg-indigo-400" />
              <p className="truncate text-sm text-slate-800" title={r.company}>{r.company}</p>
              <p className="text-xs text-slate-500">
                {timeAgo(r.at)} · {r.jobs} {r.jobs === 1 ? 'job' : 'jobs'}{r.listed > 0 ? ` · ${r.listed} listed` : ''}
              </p>
            </li>
          ))}
          {data.now.length === 0 && data.recent.length === 0 && <li className="text-xs text-slate-400">No crawls yet.</li>}
        </ol>
        </div>
      )}
      <p className="mt-3 shrink-0 text-xs text-slate-400">Last {data?.recent.length || 20} companies checked. Older ones drop off automatically.</p>
    </>
  )
  return bare ? body : <div className="flex min-h-0 w-full flex-col rounded-lg bg-white px-4 py-4 shadow-sm ring-1 ring-slate-200">{body}</div>
}

function Board({ stats, marks, setMark }) {
  const [tab, setTab] = useState('all')
  const [filters, setFilters] = useState({ q: '', location: '', experience: '', role: '', days: '', sort: '' })
  const [page, setPage] = useState(0)
  const [data, setData] = useState({ jobs: [], total: 0 })
  const [error, setError] = useState(null)
  const [loading, setLoading] = useState(true)
  const [openId, setOpenId] = useState(null)
  const [showHidden, setShowHidden] = useState(false)

  const load = useCallback(() => {
    if (tab === 'mine') { setLoading(false); return }
    setLoading(true)
    api.jobs({ ...filters, tab, limit: PAGE, offset: page * PAGE })
      .then((d) => { setData(d); setError(null) })
      .catch(setError)
      .finally(() => setLoading(false))
  }, [tab, filters, page])
  useEffect(() => { const t = setTimeout(load, 250); return () => clearTimeout(t) }, [load])

  const set = (k) => (e) => { setPage(0); setFilters((f) => ({ ...f, [k]: e.target.value })) }
  const pages = Math.ceil(data.total / PAGE)
  const hiddenHere = data.jobs.filter((j) => marks[j.id]?.mark === 'hidden').length
  const shown = data.jobs.filter((j) => showHidden || marks[j.id]?.mark !== 'hidden')
  const mine = Object.values(marks).filter((m) => m.mark !== 'hidden').sort((a, b) => b.at.localeCompare(a.at))

  return (
    <div className="space-y-4">
      <div className="-mx-4 overflow-x-auto px-4">
        <div className="flex w-max gap-1 rounded-lg bg-slate-100 p-1">
          {TABS.map(([k, label, stat]) => (
            <button key={k} onClick={() => { setTab(k); setPage(0) }}
              className={`whitespace-nowrap rounded-md px-3 py-1.5 text-sm font-medium ${tab === k ? 'bg-white text-slate-900 shadow-sm' : 'text-slate-500 hover:text-slate-700'}`}>
              {label}
              {stat && stats?.[stat] != null && <span className="ml-1.5 tabular-nums text-slate-400">{stats[stat]}</span>}
              {k === 'mine' && mine.length > 0 && <span className="ml-1.5 tabular-nums text-slate-400">{mine.length}</span>}
            </button>
          ))}
        </div>
      </div>

      {tab === 'mine' ? (
        <MyList items={mine} setMark={setMark} onOpen={setOpenId} />
      ) : (
        <>
          <div className="grid grid-cols-2 gap-2 md:grid-cols-6">
            <input className={`${inputClass} col-span-2`} placeholder="Search title or company" value={filters.q} onChange={set('q')} />
            <select className={inputClass} value={filters.role} onChange={set('role')}>
              {ROLES.map(([v, l]) => <option key={v} value={v}>{l}</option>)}
            </select>
            <select className={inputClass} value={filters.experience} onChange={set('experience')}>
              <option value="">Any level</option>
              <option value="intern">Internship</option>
              <option value="new_grad">New grad</option>
              <option value="junior">0–2 years</option>
            </select>
            <input className={inputClass} placeholder="City" value={filters.location} onChange={set('location')} />
            <select className={inputClass} value={filters.days} onChange={set('days')}>
              <option value="">Any time</option>
              <option value="1">Last 1 day</option>
              <option value="3">Last 3 days</option>
              <option value="7">Last 7 days</option>
              <option value="30">Last 30 days</option>
            </select>
          </div>
          <div className="flex flex-wrap items-center justify-between gap-2 text-sm text-slate-500">
            <span>{data.total} openings{loading ? ' · loading…' : ''}</span>
            <span className="flex items-center gap-3">
              {hiddenHere > 0 && (
                <button className="text-indigo-600 hover:underline" onClick={() => setShowHidden(!showHidden)}>
                  {showHidden ? 'Hide' : 'Show'} {hiddenHere} hidden
                </button>
              )}
              <select className={`${inputClass} w-auto`} value={filters.sort} onChange={set('sort')}>
                <option value="">Newest first</option>
                <option value="salary">Highest salary first</option>
              </select>
            </span>
          </div>
          <ErrorNote error={error} />

          <ul className="space-y-2">
            {shown.map((j) => <JobCard key={j.id} job={j} mark={marks[j.id]?.mark} setMark={setMark} onOpen={() => setOpenId(j.id)} />)}
            {!loading && shown.length === 0 && (
              <li className="rounded-lg bg-white px-4 py-10 text-center text-sm text-slate-400 ring-1 ring-slate-200">No openings match these filters.</li>
            )}
          </ul>

          {pages > 1 && (
            <div className="flex items-center justify-center gap-2 text-sm text-slate-500">
              <Button disabled={page === 0} onClick={() => { setPage(page - 1); window.scrollTo(0, 0) }}>Previous</Button>
              <span className="tabular-nums">Page {page + 1} of {pages}</span>
              <Button disabled={page + 1 >= pages} onClick={() => { setPage(page + 1); window.scrollTo(0, 0) }}>Next</Button>
            </div>
          )}
        </>
      )}

      {openId && <PublicDrawer id={openId} mark={marks[openId]?.mark} setMark={setMark} onClose={() => setOpenId(null)} />}
    </div>
  )
}

function MarkButtons({ job, mark, setMark }) {
  const btn = (m, label, on) => (
    <button onClick={(e) => { e.stopPropagation(); setMark(job, m) }}
      className={`rounded-md px-2.5 py-1 text-xs font-medium ring-1 ring-inset ${mark === m ? on : 'bg-white text-slate-600 ring-slate-300 hover:bg-slate-50'}`}>
      {mark === m ? '✓ ' : ''}{label}
    </button>
  )
  return (
    <span className="flex flex-wrap gap-1.5">
      {btn('saved', 'Save', 'bg-indigo-50 text-indigo-700 ring-indigo-200')}
      {btn('applied', 'Applied', 'bg-emerald-50 text-emerald-700 ring-emerald-200')}
      {btn('hidden', 'Not for me', 'bg-slate-100 text-slate-500 ring-slate-300')}
    </span>
  )
}

// Copies a job's link (its page on the company's site) for sharing in a
// group chat. navigator.clipboard needs https or localhost; the textarea
// fallback covers older browsers.
function CopyLink({ url, className = '' }) {
  const [copied, setCopied] = useState(false)
  const copy = async (e) => {
    e.stopPropagation()
    try {
      await navigator.clipboard.writeText(url)
    } catch {
      const t = document.createElement('textarea')
      t.value = url
      t.style.position = 'fixed'
      t.style.opacity = '0'
      document.body.appendChild(t)
      t.select()
      try { document.execCommand('copy') } catch { /* nothing else to try */ }
      t.remove()
    }
    setCopied(true)
    setTimeout(() => setCopied(false), 1500)
  }
  return (
    <button type="button" onClick={copy} aria-label="Copy the job's link"
      className={`text-sm font-medium ${copied ? 'text-emerald-600' : 'text-slate-500 hover:text-slate-700'} ${className}`}>
      {copied ? '✓ Copied' : 'Copy link'}
    </button>
  )
}

function JobCard({ job: j, mark, setMark, onOpen }) {
  const salary = formatSalary(j)
  return (
    <li onClick={onOpen} className={`cursor-pointer rounded-lg bg-white px-4 py-3 shadow-sm ring-1 ring-slate-200 hover:ring-indigo-300 ${mark === 'hidden' ? 'opacity-50' : ''}`}>
      <div className="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-1">
        <p className="text-sm font-medium text-indigo-700">{j.company}</p>
        <p className="text-xs text-slate-400">{timeAgo(j.first_seen_at)}</p>
      </div>
      <p className="mt-0.5 font-medium text-slate-900">
        {j.title}
        {j.other_batch && <Badge className="ml-2 bg-rose-50 text-rose-700 ring-rose-200" title="The posting names a graduation year other than 2027">other batch</Badge>}
      </p>
      <p className="mt-1 text-sm text-slate-600">
        {[j.location || (j.remote ? 'Remote' : ''), LEVELS[j.experience] !== '—' && LEVELS[j.experience]].filter(Boolean).join(' · ')}
        {' · '}
        {salary
          ? <span className={j.salary_state === 'below' ? 'text-slate-500' : 'font-medium text-emerald-700'}>{salary}</span>
          : <span className="text-slate-400">salary not stated</span>}
      </p>
      <div className="mt-2 flex flex-wrap items-center justify-between gap-2">
        <MarkButtons job={j} mark={mark} setMark={setMark} />
        <span className="flex items-center gap-4">
          <CopyLink url={j.url} />
          <a href={j.url} target="_blank" rel="noreferrer noopener" onClick={(e) => e.stopPropagation()}
            className="text-sm font-medium text-indigo-600 hover:underline">Company page ↗</a>
        </span>
      </div>
    </li>
  )
}

function MyList({ items, setMark, onOpen }) {
  if (items.length === 0) {
    return <p className="rounded-lg bg-white px-4 py-10 text-center text-sm text-slate-400 ring-1 ring-slate-200">
      Nothing saved yet. Use Save or Applied on a job; the list stays in this browser.
    </p>
  }
  return (
    <ul className="space-y-2">
      {items.map(({ job, mark, at }) => (
        <li key={job.id} onClick={() => onOpen(job.id)} className="cursor-pointer rounded-lg bg-white px-4 py-3 shadow-sm ring-1 ring-slate-200 hover:ring-indigo-300">
          <div className="flex flex-wrap items-baseline justify-between gap-2">
            <p className="text-sm font-medium text-indigo-700">{job.company}</p>
            <p className="text-xs text-slate-400">{mark === 'applied' ? 'applied' : 'saved'} {timeAgo(at)}</p>
          </div>
          <p className="mt-0.5 font-medium text-slate-900">{job.title}</p>
          {job.location && <p className="mt-1 text-sm text-slate-600">{job.location}</p>}
          <div className="mt-2 flex flex-wrap items-center justify-between gap-2">
            <MarkButtons job={job} mark={mark} setMark={setMark} />
            <span className="flex items-center gap-4">
              <CopyLink url={job.url} />
              <a href={job.url} target="_blank" rel="noreferrer noopener" onClick={(e) => e.stopPropagation()}
                className="text-sm font-medium text-indigo-600 hover:underline">Company page ↗</a>
            </span>
          </div>
        </li>
      ))}
    </ul>
  )
}

function PublicDrawer({ id, mark, setMark, onClose }) {
  const [job, setJob] = useState(null)
  const [error, setError] = useState(null)

  useEffect(() => {
    setJob(null); setError(null)
    api.job(id).then(setJob).catch(() => setError(new Error('This opening is no longer listed. It may have closed.')))
  }, [id])
  useEffect(() => {
    const onKey = (e) => e.key === 'Escape' && onClose()
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [onClose])

  return (
    <div className="fixed inset-0 z-20 flex justify-end bg-slate-900/30" onClick={onClose}>
      <aside className="h-full w-full max-w-2xl overflow-y-auto bg-white p-5 shadow-xl sm:p-6" onClick={(e) => e.stopPropagation()}>
        <div className="flex items-start justify-between gap-4">
          <div className="min-w-0">
            <p className="text-sm font-medium text-indigo-600">{job?.company}</p>
            <h2 className="mt-0.5 text-xl font-semibold text-slate-900">{job?.title || (error ? '' : 'Loading…')}</h2>
            {job && <p className="mt-1 text-sm text-slate-500">{[job.location, LEVELS[job.experience] !== '—' && LEVELS[job.experience], formatSalary(job) || 'salary not stated'].filter(Boolean).join(' · ')}</p>}
          </div>
          <Button onClick={onClose} aria-label="Close">Close</Button>
        </div>
        <ErrorNote error={error} />
        {job && (
          <>
            <div className="mt-4 flex flex-wrap items-center gap-2">
              <a href={job.url} target="_blank" rel="noreferrer noopener" className="rounded-md bg-indigo-600 px-3 py-1.5 text-sm font-medium text-white shadow-sm hover:bg-indigo-500">Apply on company page ↗</a>
              <CopyLink url={job.url} className="px-1" />
              {job.alt_urls?.map((u, i) => <a key={u} href={u} target="_blank" rel="noreferrer noopener" className="text-sm text-indigo-600 hover:underline">Other link {i + 1} ↗</a>)}
              {job.closed && <Badge className="bg-slate-100 text-slate-500 ring-slate-200">posting closed</Badge>}
            </div>
            <div className="mt-3"><MarkButtons job={job} mark={mark} setMark={setMark} /></div>
            {job.salary_text && <p className="mt-3 text-sm text-slate-500">Salary as written: “{job.salary_text}”</p>}
            <p className="mt-1 text-xs text-slate-400">First seen {timeAgo(job.first_seen_at)}{job.posted_at ? ` · posted ${timeAgo(job.posted_at)}` : ''}</p>
            <h3 className="mt-6 text-sm font-semibold text-slate-900">Description</h3>
            <p className="mt-2 whitespace-pre-line break-words text-sm leading-6 text-slate-700">{job.description || 'No description captured. Open the company page.'}</p>
          </>
        )}
      </aside>
    </div>
  )
}
