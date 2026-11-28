package server

import (
	"context"
	"encoding/json"
	"hash/fnv"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/abjelosevic88/pocket-homelab-core/internal/store"
	coreSDK "github.com/abjelosevic88/pocket-homelab-core/sdk"
)

// Health checks and the fleet view.
//
// Every registered app is checked once per HEALTH_INTERVAL, but not all at
// once: each app has its own fixed place in the interval (from its slug), so
// 100 apps don't hit the box and Core's single database connection in the same
// second. Right after Core starts, one quick pass (a few at a time) gets every
// status fresh. What an app's /healthz says beyond "ok" (the SDK outbox, its
// version) is kept in memory for the fleet view.

// appHealth is the latest check of one app, as seen by the fleet view.
type appHealth struct {
	CheckedAt time.Time
	Millis    int64
	Outbox    *outboxHealth
}

// outboxHealth is the "core_outbox" block the SDK's /healthz reports.
type outboxHealth struct {
	Pending         int `json:"pending"`
	Retrying        int `json:"retrying"`
	ActionsPending  int `json:"actions_pending"`
	ActionsRetrying int `json:"actions_retrying"`
}

// fleetState lives on the Server: the latest checks, one pass at a time.
type fleetState struct {
	healthSeen sync.Map // slug → appHealth
	healthPass sync.Mutex
	firstPass  sync.Once
	dbWait     dbWait
}

// healthSlot is where in the interval an app is checked: stable per slug.
func healthSlot(slug string, interval time.Duration) time.Duration {
	h := fnv.New32a()
	h.Write([]byte(slug))
	return time.Duration(uint64(h.Sum32())*uint64(interval/time.Millisecond)>>32) * time.Millisecond
}

// checkAllApps runs one pass. The first pass after start checks everyone
// quickly; later passes spread the checks over the interval in each app's slot.
func (s *Server) checkAllApps(ctx context.Context) {
	if !s.fleet.healthPass.TryLock() {
		return // the previous pass is still walking its slots
	}
	defer s.fleet.healthPass.Unlock()
	apps, err := s.store.ListApps(ctx)
	if err != nil {
		return
	}
	present := map[string]bool{}
	for i := range apps {
		present[apps[i].Slug] = true
	}
	quick := false
	s.fleet.firstPass.Do(func() { quick = true })
	interval := s.cfg.HealthInterval
	sem := make(chan struct{}, 4)
	if quick {
		sem = make(chan struct{}, 8)
	}
	sort.Slice(apps, func(i, j int) bool {
		return healthSlot(apps[i].Slug, interval) < healthSlot(apps[j].Slug, interval)
	})
	start := time.Now()
	var wg sync.WaitGroup
	for i := range apps {
		a := &apps[i]
		if !quick {
			// Stay inside 90% of the interval so a pass ends before the next tick.
			at := start.Add(healthSlot(a.Slug, interval) * 9 / 10)
			if d := time.Until(at); d > 0 {
				select {
				case <-ctx.Done():
					wg.Wait()
					return
				case <-time.After(d):
				}
			}
		}
		if _, busy := s.removing.Load(a.Slug); busy {
			continue
		}
		select {
		case sem <- struct{}{}:
		case <-ctx.Done():
			wg.Wait()
			return
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			s.checkApp(polled(ctx), a)
		}()
	}
	wg.Wait()
	s.fleet.healthSeen.Range(func(k, _ any) bool {
		if !present[k.(string)] {
			s.fleet.healthSeen.Delete(k)
		}
		return true
	})
	s.forgetApps(ctx, present)
}

func (s *Server) checkApp(ctx context.Context, a *store.App) {
	status, version, msg := "ok", "", ""
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	began := time.Now()
	seen := appHealth{}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.URL+a.HealthPath, nil)
	if err != nil {
		status, msg = "down", err.Error()
	} else {
		res, err := s.http.Do(req)
		if err != nil {
			status, msg = "down", trimErr(err)
		} else {
			var body struct {
				Status  string        `json:"status"`
				Version string        `json:"version"`
				Outbox  *outboxHealth `json:"core_outbox"`
			}
			_ = json.NewDecoder(http.MaxBytesReader(nil, res.Body, 64<<10)).Decode(&body)
			res.Body.Close()
			if res.StatusCode >= 400 {
				status, msg = "down", "HTTP "+res.Status
			}
			version = body.Version
			seen.Outbox = body.Outbox
		}
	}
	seen.CheckedAt, seen.Millis = time.Now(), time.Since(began).Milliseconds()
	s.fleet.healthSeen.Store(a.Slug, seen)
	if a.Status != status && a.Status != "unknown" {
		_ = s.hub.Publish(context.WithoutCancel(ctx), &store.Event{Topic: "core.app." + status, Source: "core", Subject: "app:" + a.Slug, Payload: mustJSON(map[string]any{"slug": a.Slug, "name": a.Name, "error": msg})})
	}
	_ = s.store.SetAppHealth(context.WithoutCancel(ctx), a.ID, status, version, msg)
	s.noteHealth(context.WithoutCancel(ctx), a, status, msg)
}

// ---------- database wait ----------

// dbWait keeps the last sample of the store's connection-pool stats so the
// fleet view can say how long requests waited for Core's one database
// connection lately, not only since start.
type dbWait struct {
	mu        sync.Mutex
	at        time.Time
	count     int64
	duration  time.Duration
	recentN   int64
	recentAvg time.Duration
}

func (s *Server) dbWaitNow() map[string]any {
	st := s.store.DB.Stats()
	w := &s.fleet.dbWait
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.at.IsZero() || time.Since(w.at) >= time.Minute {
		if !w.at.IsZero() {
			w.recentN = st.WaitCount - w.count
			w.recentAvg = 0
			if w.recentN > 0 {
				w.recentAvg = (st.WaitDuration - w.duration) / time.Duration(w.recentN)
			}
		}
		w.at, w.count, w.duration = time.Now(), st.WaitCount, st.WaitDuration
	}
	avg := time.Duration(0)
	if st.WaitCount > 0 {
		avg = st.WaitDuration / time.Duration(st.WaitCount)
	}
	return map[string]any{
		"in_use": st.InUse, "waits_total": st.WaitCount, "wait_ms_total": st.WaitDuration.Milliseconds(),
		"wait_ms_avg":  float64(avg.Microseconds()) / 1000,
		"recent_waits": w.recentN, "recent_wait_ms_avg": float64(w.recentAvg.Microseconds()) / 1000,
	}
}

// ---------- fleet view ----------

type fleetApp struct {
	Slug        string        `json:"slug"`
	Name        string        `json:"name"`
	Icon        string        `json:"icon,omitempty"`
	URL         string        `json:"url,omitempty"`
	Status      string        `json:"status"`
	LastError   string        `json:"last_error,omitempty"`
	CheckedAt   string        `json:"checked_at,omitempty"`
	Millis      int64         `json:"health_ms"`
	Version     string        `json:"version,omitempty"`
	Latest      string        `json:"latest,omitempty"`
	Behind      bool          `json:"behind"`
	SDK         string        `json:"sdk,omitempty"`
	SDKOld      bool          `json:"sdk_old"`
	Outbox      *outboxHealth `json:"outbox,omitempty"`
	HooksFailed int           `json:"hooks_failed"`   // webhook deliveries to this app that gave up, last 24 h
	HooksRetry  int           `json:"hooks_retrying"` // still being retried
	Issues      []string      `json:"issues"`
}

// handleFleet is GET /api/v1/fleet (admin): one row per registered app with
// whatever needs a look, worst first, and Core's own numbers.
func (s *Server) handleFleet(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	apps, err := s.store.ListApps(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	latest := s.fleetLatest(ctx)
	failed, retrying := s.fleetHooks(ctx)
	rows := make([]fleetApp, 0, len(apps))
	need := 0
	for _, a := range apps {
		if a.Slug == "core" {
			continue
		}
		var m Manifest
		_ = json.Unmarshal(a.Manifest, &m)
		row := fleetApp{Slug: a.Slug, Name: a.Name, Icon: a.Icon, URL: firstNonEmpty(a.PublicURL, a.URL), Status: a.Status, LastError: a.LastError,
			CheckedAt: a.LastCheckAt, Version: strings.TrimPrefix(a.Version, "v"), SDK: m.SDK, SDKOld: m.SDK != coreSDK.SDKVersion,
			HooksFailed: failed[a.ID], HooksRetry: retrying[a.ID], Issues: []string{}}
		if v, ok := s.fleet.healthSeen.Load(a.Slug); ok {
			h := v.(appHealth)
			row.Millis, row.Outbox = h.Millis, h.Outbox
		}
		if l := latest[a.Slug]; l != "" {
			row.Latest = l
			row.Behind = semverNewer(a.Version, l)
		}
		switch a.Status {
		case "down":
			row.Issues = append(row.Issues, "Not answering")
		case "unknown":
			row.Issues = append(row.Issues, "Not checked yet")
		}
		if o := row.Outbox; o != nil {
			if o.Retrying > 0 {
				row.Issues = append(row.Issues, plural(o.Retrying, "event", "events")+" not reaching Core")
			}
			if o.ActionsRetrying > 0 {
				row.Issues = append(row.Issues, plural(o.ActionsRetrying, "action", "actions")+" in other apps keep failing")
			}
		}
		if row.HooksFailed > 0 {
			row.Issues = append(row.Issues, plural(row.HooksFailed, "event", "events")+" Core could not deliver to it today")
		}
		if row.Millis >= 3000 {
			row.Issues = append(row.Issues, "Slow to answer")
		}
		if len(row.Issues) > 0 {
			need++
		}
		rows = append(rows, row)
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if len(rows[i].Issues) != len(rows[j].Issues) {
			return len(rows[i].Issues) > len(rows[j].Issues)
		}
		return strings.ToLower(rows[i].Name) < strings.ToLower(rows[j].Name)
	})
	behind, sdkOld := 0, 0
	for _, r := range rows {
		if r.Behind {
			behind++
		}
		if r.SDKOld {
			sdkOld++
		}
	}
	ds, _ := s.store.DeliveryStats(ctx)
	writeJSON(w, http.StatusOK, map[string]any{
		"apps": rows, "need_a_look": need, "behind": behind, "sdk_old": sdkOld, "sdk_current": coreSDK.SDKVersion,
		"core": map[string]any{
			"version": Version, "uptime_s": int(time.Since(s.started).Seconds()), "listeners": s.hub.Live(),
			"deliveries": ds, "db": s.dbWaitNow(), "health_interval_s": int(s.cfg.HealthInterval.Seconds()),
		},
	})
}

// fleetLatest is the newest release per slug from the cached catalog (no
// network call here; empty when there is no installer).
func (s *Server) fleetLatest(ctx context.Context) map[string]string {
	out := map[string]string{}
	if s.inst == nil {
		return out
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	rels, err := s.inst.Catalog(ctx, false)
	if err != nil {
		return out
	}
	covered := map[string]bool{}
	for _, rel := range rels {
		covered[rel.Slug] = true
		out[rel.Slug] = rel.Version
	}
	for _, rel := range s.binaryReleases(ctx, false, covered) {
		out[rel.Slug] = rel.Version
	}
	return out
}

// fleetHooks counts webhook deliveries per receiving app: given up in the
// last 24 h, and still retrying.
func (s *Server) fleetHooks(ctx context.Context) (failed, retrying map[int64]int) {
	failed, retrying = map[int64]int{}, map[int64]int{}
	rows, err := s.store.DB.QueryContext(ctx, `SELECT w.app_id, d.status, COUNT(*) FROM deliveries d JOIN webhooks w ON w.id=d.webhook_id
		WHERE w.app_id IS NOT NULL AND ((d.status='failed' AND d.created_at >= ?) OR (d.status='pending' AND d.attempts > 0)) GROUP BY w.app_id, d.status`,
		store.Stamp(time.Now().Add(-24*time.Hour)))
	if err != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var st string
		var n int
		if rows.Scan(&id, &st, &n) == nil {
			if st == "failed" {
				failed[id] = n
			} else {
				retrying[id] = n
			}
		}
	}
	return
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}
