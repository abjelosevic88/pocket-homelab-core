package server

import (
	"net/http"
	"sort"
	"strings"
	"time"

	coreSDK "github.com/abjelosevic88/pocket-homelab-core/sdk"
)

// handleHomelab is Core's own server-wide read for admins (docs/homelab.md):
// every app's deployments (versions over time) and daily use, counts only.
// An app reads it with its own pca_ token for one admin whose link (that app
// → core, homelab:admin-read) is on; the link state is checked like any other,
// including admin_only for a person who is not an admin.
//
//	GET /api/v1/homelab?user=admin@box&since=YYYY-MM-DD
func (s *Server) handleHomelab(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	caller := principalFrom(ctx)
	if caller.App == nil {
		writeErr(w, http.StatusForbidden, "apps only")
		return
	}
	u, err := s.linkPerson(ctx, r.URL.Query().Get("user"))
	if err != nil {
		writeJSON(w, http.StatusForbidden, map[string]any{"error": "unknown person", "reason": "unknown_user"})
		return
	}
	l, err := s.store.FindLink(ctx, caller.App.ID, coreTarget, scopeHomelab)
	state := linkNotDeclared
	if err == nil {
		state = s.linkState(ctx, l, u)
	}
	if state != linkOn {
		writeJSON(w, http.StatusForbidden, map[string]any{"error": "core " + scopeHomelab + ": " + linkStateText[state], "reason": state, "scope": scopeHomelab})
		return
	}
	now := time.Now().UTC()
	since := now.AddDate(0, 0, -90)
	if v := strings.TrimSpace(r.URL.Query().Get("since")); v != "" {
		t, err := time.Parse("2006-01-02", v)
		if err != nil {
			writeErr(w, http.StatusBadRequest, "since: YYYY-MM-DD")
			return
		}
		since = t
	}
	if min := now.AddDate(0, 0, -400); since.Before(min) {
		since = min
	}
	sinceDay := since.Format("2006-01-02")
	s.store.TouchLinks(ctx, []int64{l.ID})

	out := coreSDK.HomelabReport{
		SchemaVersion: coreSDK.HomelabSchema, App: coreTarget, Complete: true,
		Since: sinceDay, Until: now.Format("2006-01-02"), GeneratedAt: now.Format(time.RFC3339),
		Metrics: map[string]string{
			"sessions":         "Sign-ins and session refreshes",
			"people":           "Different people",
			"link_calls":       "Calls from other apps for someone",
			"events_published": "Events published",
		},
		Days: []coreSDK.HomelabDay{}, Events: []coreSDK.HomelabEvent{}, Apps: []coreSDK.HomelabApp{},
	}
	names := map[string]string{"core": "Pocket Core"}
	apps, err := s.store.ListApps(ctx)
	if err != nil {
		s.fail(w, err, "apps")
		return
	}
	for _, a := range apps {
		names[a.Slug] = a.Name
		out.Apps = append(out.Apps, coreSDK.HomelabApp{Slug: a.Slug, Name: a.Name, Version: a.Version, URL: a.URL, PublicURL: a.EffectivePublicURL(), Status: a.Status})
	}
	out.Apps = append(out.Apps, coreSDK.HomelabApp{Slug: "core", Name: "Pocket Core", Version: Version, URL: s.publicBase(), PublicURL: s.publicBase(), Status: "ok"})
	sort.Slice(out.Apps, func(i, j int) bool { return out.Apps[i].Slug < out.Apps[j].Slug })

	usage, err := s.store.UsageSince(ctx, sinceDay)
	if err != nil {
		s.fail(w, err, "usage")
		return
	}
	for _, u := range usage {
		out.Days = append(out.Days, coreSDK.HomelabDay{Day: u.Day, Target: u.App, Name: names[u.App], Metric: u.Metric, Value: float64(u.N)})
	}
	vers, err := s.store.AppVersionsSince(ctx, since.Format(time.RFC3339))
	if err != nil {
		s.fail(w, err, "versions")
		return
	}
	for i := len(vers) - 1; i >= 0 && len(out.Events) < 2000; i-- {
		v := vers[i]
		detail := "first seen"
		if v.Previous != "" {
			detail = "from " + v.Previous
		}
		out.Events = append(out.Events, coreSDK.HomelabEvent{At: v.SeenAt, Target: v.App, Name: v.Version, Kind: "deploy", Value: 1, Detail: detail})
	}
	if len(out.Events) < len(vers) {
		out.Complete = false
	}
	writeJSON(w, http.StatusOK, out)
}
