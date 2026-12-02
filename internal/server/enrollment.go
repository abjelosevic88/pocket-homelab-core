package server

import (
	"context"
	"crypto/subtle"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/abjelosevic88/pocket-homelab-core/internal/store"
	"github.com/go-chi/chi/v5"
)

// Enrollment (docs/spec.md §2). An app joins the box once with a key and from then
// on uses its own pca_ token. Keys never take over an app that is already enrolled, so an app
// holding a key cannot become another app (new token, new sign-in client secret, new URLs):
//
//   - the shared registration key (pcreg_) only creates apps that do not exist yet;
//   - an enrollment key (pcenr_) is for one slug and one registration; one an admin mints for a
//     slug that is already enrolled is the admin's approval to replace that app.
//
// The only other way back in is the lost first answer: a key registration minted a token the
// app may never have received, so the same key may enroll the app again while that token is
// younger than unclaimedWindow and has never been used.
const (
	unclaimedWindow  = 30 * time.Minute
	installKeyTTL    = 24 * time.Hour
	manualKeyTTL     = 24 * time.Hour
	maxManualKeyTTL  = 7 * 24 * time.Hour
	enrollKeyPrefix  = "pcenr_"
	alreadyEnrolled  = " is already enrolled on this box. An admin can allow a new enrollment: Core → Apps → the app → New enrollment key."
	sharedKeyRefused = "registration key rejected"
)

// checkEnrollment decides a key registration of slug. status 0 = go ahead; existing is the
// app being replaced (nil = a new app) and ek the enrollment key used (nil = the shared key).
func (s *Server) checkEnrollment(ctx context.Context, tok, sharedKey, slug string) (existing *store.App, ek *store.EnrollmentKey, status int, msg string) {
	if a, err := s.store.GetAppBySlug(ctx, slug); err == nil {
		existing = a
	}
	if strings.HasPrefix(tok, enrollKeyPrefix) {
		k, err := s.store.GetEnrollmentKey(ctx, tok)
		switch {
		case err != nil:
			return nil, nil, http.StatusUnauthorized, "enrollment key rejected"
		case k.Slug != slug:
			return nil, nil, http.StatusForbidden, "this enrollment key is for " + k.Slug + ", not " + slug
		case k.Expired(time.Now()):
			return nil, nil, http.StatusUnauthorized, "enrollment key expired; an admin can make a new one"
		}
		if k.UsedAt != "" {
			// Used once already: only its own app, still holding a token it may never have received.
			if existing != nil && k.AppID == existing.ID && s.store.AppTokenUnclaimed(ctx, existing.ID, unclaimedWindow) {
				return existing, k, 0, ""
			}
			return nil, nil, http.StatusUnauthorized, "enrollment key already used; an admin can make a new one"
		}
		if existing != nil && !k.ReplaceOK {
			return nil, nil, http.StatusConflict, appName(slug) + alreadyEnrolled
		}
		if ok, err := s.store.ClaimEnrollmentKey(ctx, k.ID); err != nil || !ok {
			return nil, nil, http.StatusConflict, "enrollment key is being used by another registration; try again"
		}
		return existing, k, 0, ""
	}
	if sharedKey == "" || subtle.ConstantTimeCompare([]byte(tok), []byte(sharedKey)) != 1 {
		return nil, nil, http.StatusUnauthorized, sharedKeyRefused
	}
	if existing != nil && !s.store.AppTokenUnclaimed(ctx, existing.ID, unclaimedWindow) {
		return nil, nil, http.StatusConflict, appName(slug) + alreadyEnrolled
	}
	return existing, nil, 0, ""
}

// handleCreateEnrollmentKey mints a one-time key for one slug. For a slug already enrolled the
// key replaces that app (its token and sign-in secret) when used: that is the admin's approval.
func (s *Server) handleCreateEnrollmentKey(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Slug  string `json:"slug"`
		Hours int    `json:"hours"`
	}
	if err := decode(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	in.Slug = strings.ToLower(strings.TrimSpace(in.Slug))
	if !slugRe.MatchString(in.Slug) {
		writeErr(w, http.StatusBadRequest, "slug must be lowercase letters, digits and dashes")
		return
	}
	ttl := manualKeyTTL
	if in.Hours > 0 {
		ttl = min(time.Duration(in.Hours)*time.Hour, maxManualKeyTTL)
	}
	ctx := r.Context()
	_, err := s.store.GetAppBySlug(ctx, in.Slug)
	replace := err == nil
	purpose := "manual"
	if replace {
		purpose = "reenroll"
	}
	var by int64
	if u := userFrom(ctx); u != nil {
		by = u.ID
	}
	plain, k, err := s.store.CreateEnrollmentKey(ctx, in.Slug, purpose, replace, by, ttl)
	if err != nil {
		s.fail(w, err, "create enrollment key")
		return
	}
	s.store.PruneEnrollmentKeys(ctx)
	s.log.Info("enrollment key created", "slug", in.Slug, "replace", replace, "by", by)
	writeJSON(w, http.StatusCreated, map[string]any{"key": plain, "enrollment_key": k})
}

func (s *Server) handleListEnrollmentKeys(w http.ResponseWriter, r *http.Request) {
	ks, err := s.store.ListEnrollmentKeys(r.Context())
	if err != nil {
		s.fail(w, err, "list enrollment keys")
		return
	}
	writeJSON(w, http.StatusOK, ks)
}

func (s *Server) handleDeleteEnrollmentKey(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bad id")
		return
	}
	if err := s.store.DeleteEnrollmentKey(r.Context(), id); err != nil {
		s.fail(w, err, "delete enrollment key")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
