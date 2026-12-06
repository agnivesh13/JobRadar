package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"jobradar/internal/store"
)

// The static snapshot of the public site, for hosting on Cloudflare Pages
// while the crawler runs elsewhere. It holds exactly what the public API
// serves (PublicJob: no fit score, reason or application status) for the
// listed jobs, and the browser filters it.
//
//	<out>/jobs.json       the list: every listed job without its description
//	<out>/jobs/<id>.json  one job with its description, for the detail view

// SnapshotJob is a list entry: the public fields plus the role families its
// title belongs to (the role filter runs in the browser, so the server-side
// regexes are applied here).
type SnapshotJob struct {
	PublicJob
	Roles []string `json:"roles"`
}

type Snapshot struct {
	GeneratedAt time.Time      `json:"generated_at"`
	Stats       map[string]int `json:"stats"`
	Activity    activityView   `json:"activity"`
	Jobs        []SnapshotJob  `json:"jobs"`
}

// exportPage is ListJobs' largest page.
const exportPage = 500

// listAll pages through every listed job matching f.
func listAll(ctx context.Context, st *store.Store, f store.JobFilter) ([]store.JobRow, error) {
	f.Status, f.Sort, f.Limit = "any", "newest", exportPage
	var all []store.JobRow
	for f.Offset = 0; ; f.Offset += exportPage {
		rows, _, err := st.ListJobs(ctx, f)
		if err != nil {
			return nil, err
		}
		all = append(all, rows...)
		if len(rows) < exportPage {
			return all, nil
		}
	}
}

// ExportStatic writes the snapshot into dir, replacing what was there, and
// returns a hash of its content that ignores the generation time, so a
// publisher can skip uploading a snapshot that did not change.
func ExportStatic(ctx context.Context, st *store.Store, dir string) (string, error) {
	rows, err := listAll(ctx, st, store.JobFilter{})
	if err != nil {
		return "", err
	}
	roles := map[int64][]string{}
	names := make([]string, 0, len(store.RoleFamilies))
	for name := range store.RoleFamilies {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		in, err := listAll(ctx, st, store.JobFilter{Role: name})
		if err != nil {
			return "", err
		}
		for _, j := range in {
			roles[j.ID] = append(roles[j.ID], name)
		}
	}
	stats, err := st.Stats(ctx)
	if err != nil {
		return "", err
	}
	now, recent, err := st.Activity(ctx, ActivityMax)
	if err != nil {
		return "", err
	}

	snap := Snapshot{
		GeneratedAt: time.Now().UTC().Truncate(time.Second),
		Stats: map[string]int{
			"companies": stats.Companies, "listed": len(rows),
		},
		Activity: activityView{Now: now, Recent: recent},
		Jobs:     make([]SnapshotJob, len(rows)),
	}
	for i, j := range rows {
		p := toPublic(j)
		p.Description = ""
		snap.Jobs[i] = SnapshotJob{PublicJob: p, Roles: roles[j.ID]}
		if snap.Jobs[i].Roles == nil {
			snap.Jobs[i].Roles = []string{}
		}
		switch j.SalaryState {
		case "above":
			snap.Stats["listed_stated"]++
		case "unknown":
			snap.Stats["listed_unknown"]++
		}
	}

	// Build the new snapshot beside the old one and swap, so a crash never
	// leaves half a snapshot behind.
	tmp := dir + ".tmp"
	if err := os.RemoveAll(tmp); err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Join(tmp, "jobs"), 0o755); err != nil {
		return "", err
	}
	h := sha256.New()
	write := func(name string, v any, hashed any) error {
		b, err := json.Marshal(v)
		if err != nil {
			return err
		}
		hb, _ := json.Marshal(hashed)
		fmt.Fprintf(h, "%s\x00%s\x00", name, hb)
		return os.WriteFile(filepath.Join(tmp, name), b, 0o644)
	}
	for _, j := range rows {
		full, err := st.GetListedJob(ctx, j.ID)
		if errors.Is(err, pgx.ErrNoRows) {
			continue // unlisted since the list was read; its detail view says so
		}
		if err != nil {
			return "", fmt.Errorf("job %d: %w", j.ID, err)
		}
		p := toPublic(full)
		name := filepath.Join("jobs", strconv.FormatInt(j.ID, 10)+".json")
		if err := write(name, p, p); err != nil {
			return "", err
		}
	}
	unstamped := snap
	unstamped.GeneratedAt = time.Time{}
	if err := write("jobs.json", snap, unstamped); err != nil {
		return "", err
	}
	if err := os.RemoveAll(dir); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, dir); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
