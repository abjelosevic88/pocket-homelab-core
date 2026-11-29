package server

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/abjelosevic88/pocket-homelab-core/internal/store"
	coreSDK "github.com/abjelosevic88/pocket-homelab-core/sdk"
)

// Spaces (docs/spaces.md): groups of people items can be shared with, made
// by the people themselves. The household (every active account) is always
// there and not stored. Apps read a person's spaces (GET /api/v1/spaces) and
// store "household" or "space:<n>" next to an item.

const (
	maxSpacesPerPerson = 30
	maxSpaceMembers    = 50
)

// spaceView turns a stored space into the shape apps and people read.
func spaceView(sp store.Space) coreSDK.Space {
	out := coreSDK.Space{ID: "space:" + strconv.FormatInt(sp.ID, 10), Name: sp.Name, Kind: sp.Kind, Members: []coreSDK.SpaceMember{}}
	for _, m := range sp.Members {
		out.Members = append(out.Members, coreSDK.SpaceMember{Email: m.Email, Name: m.Name})
	}
	return out
}

// spacesOf is the household first, then the person's own spaces.
func (s *Server) spacesOf(ctx context.Context, u *store.User) ([]coreSDK.Space, []store.Space, error) {
	users, err := s.store.ListUsers(ctx)
	if err != nil {
		return nil, nil, err
	}
	home := coreSDK.Space{ID: coreSDK.ShareHousehold, Name: "Everyone at home", Kind: "household", Members: []coreSDK.SpaceMember{}}
	for _, x := range users {
		if !x.Disabled {
			home.Members = append(home.Members, coreSDK.SpaceMember{Email: x.Email, Name: x.Name})
		}
	}
	own, err := s.store.SpacesFor(ctx, u.ID)
	if err != nil {
		return nil, nil, err
	}
	out := []coreSDK.Space{home}
	for _, sp := range own {
		out = append(out, spaceView(sp))
	}
	return out, own, nil
}

// handleAppSpaces lists a person's spaces for an app.
//
//	GET /api/v1/spaces?user=a@b.c
func (s *Server) handleAppSpaces(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	u, err := s.linkPerson(ctx, r.URL.Query().Get("user"))
	if err != nil {
		writeJSON(w, http.StatusOK, []coreSDK.Space{})
		return
	}
	out, _, err := s.spacesOf(ctx, u)
	if err != nil {
		s.fail(w, err, "spaces")
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// ---- the person's own page (Your spaces) ----

func (s *Server) spacesPerson(w http.ResponseWriter, r *http.Request) *store.User {
	p := principalFrom(r.Context())
	if p.User == nil || p.User.Disabled {
		writeErr(w, http.StatusForbidden, "people only")
		return nil
	}
	return p.User
}

func canManageSpace(p *Principal, sp *store.Space) bool {
	return p != nil && p.User != nil && (sp.CreatedBy == p.User.ID || sp.CreatedBy == 0 || p.IsAdmin())
}

// handleMySpaces: GET /api/v1/me/spaces → the household and the person's spaces,
// each with whether they may manage or delete it.
func (s *Server) handleMySpaces(w http.ResponseWriter, r *http.Request) {
	u := s.spacesPerson(w, r)
	if u == nil {
		return
	}
	all, own, err := s.spacesOf(r.Context(), u)
	if err != nil {
		s.fail(w, err, "spaces")
		return
	}
	type row struct {
		coreSDK.Space
		SpaceID   int64 `json:"space_id,omitempty"`
		CanManage bool  `json:"can_manage"`
		CanDelete bool  `json:"can_delete"`
	}
	p := principalFrom(r.Context())
	out := []row{{Space: all[0]}}
	for i, sp := range own {
		can := canManageSpace(p, &sp)
		out = append(out, row{Space: all[i+1], SpaceID: sp.ID, CanManage: can, CanDelete: can})
	}
	writeJSON(w, http.StatusOK, out)
}

type spaceInput struct {
	Name    *string  `json:"name"`
	Kind    *string  `json:"kind"`
	Members []string `json:"members"` // emails; the person saving is always kept in
}

// spaceMembers turns emails into active accounts, with the person saving first.
func (s *Server) spaceMemberIDs(ctx context.Context, me *store.User, emails []string) ([]int64, error) {
	ids := []int64{me.ID}
	seen := map[int64]bool{me.ID: true}
	for _, e := range emails {
		x, err := s.linkPerson(ctx, e)
		if err != nil {
			return nil, errors.New("there is no account for " + strings.TrimSpace(e))
		}
		if !seen[x.ID] {
			seen[x.ID] = true
			ids = append(ids, x.ID)
		}
	}
	if len(ids) > maxSpaceMembers {
		return nil, errors.New("a space holds at most 50 people")
	}
	return ids, nil
}

func cleanSpaceName(n string) string { return oneLineCut(n, 60) }

func cleanSpaceKind(k string) string {
	if k == "partner" {
		return k
	}
	return "custom"
}

// handleCreateSpace: POST /api/v1/me/spaces {"name": "Us two", "kind": "partner", "members": ["b@c.d"]}
func (s *Server) handleCreateSpace(w http.ResponseWriter, r *http.Request) {
	u := s.spacesPerson(w, r)
	if u == nil {
		return
	}
	var in spaceInput
	if err := decode(r, &in); err != nil || in.Name == nil {
		writeErr(w, http.StatusBadRequest, "name required")
		return
	}
	sp := store.Space{Name: cleanSpaceName(*in.Name), Kind: "custom", CreatedBy: u.ID}
	if in.Kind != nil {
		sp.Kind = cleanSpaceKind(*in.Kind)
	}
	if sp.Name == "" {
		writeErr(w, http.StatusBadRequest, "give the space a name")
		return
	}
	if own, err := s.store.SpacesFor(r.Context(), u.ID); err == nil && len(own) >= maxSpacesPerPerson {
		writeErr(w, http.StatusBadRequest, "you are in 30 spaces already")
		return
	}
	ids, err := s.spaceMemberIDs(r.Context(), u, in.Members)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if sp.Kind == "partner" && len(ids) != 2 {
		writeErr(w, http.StatusBadRequest, "a partner space is you and one other person")
		return
	}
	if err := s.store.SaveSpace(r.Context(), &sp, ids); err != nil {
		s.fail(w, err, "save space")
		return
	}
	s.spaceChanged(r.Context(), sp.ID, "created")
	saved, _ := s.store.GetSpace(r.Context(), sp.ID)
	writeJSON(w, http.StatusCreated, spaceView(*saved))
}

// mySpace reads a space the person is in (404 otherwise: others' spaces are not theirs to see).
func (s *Server) mySpace(w http.ResponseWriter, r *http.Request, u *store.User) *store.Space {
	sp, err := s.store.GetSpace(r.Context(), idParam(r, "id"))
	if err == nil {
		for _, m := range sp.Members {
			if m.UserID == u.ID {
				return sp
			}
		}
	}
	writeErr(w, http.StatusNotFound, "no such space")
	return nil
}

// handleUpdateSpace: PUT /api/v1/me/spaces/{id} — any member may rename it;
// only whoever made it (or an admin) may change its kind or who is in it.
func (s *Server) handleUpdateSpace(w http.ResponseWriter, r *http.Request) {
	u := s.spacesPerson(w, r)
	if u == nil {
		return
	}
	sp := s.mySpace(w, r, u)
	if sp == nil {
		return
	}
	var in spaceInput
	if err := decode(r, &in); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	changingKind := in.Kind != nil && cleanSpaceKind(*in.Kind) != sp.Kind
	if (in.Members != nil || changingKind) && !canManageSpace(principalFrom(r.Context()), sp) {
		writeErr(w, http.StatusForbidden, "only the person who made this space can change who is in it")
		return
	}
	if in.Name != nil {
		if sp.Name = cleanSpaceName(*in.Name); sp.Name == "" {
			writeErr(w, http.StatusBadRequest, "give the space a name")
			return
		}
	}
	if in.Kind != nil {
		sp.Kind = cleanSpaceKind(*in.Kind)
	}
	ids := make([]int64, 0, len(sp.Members))
	for _, m := range sp.Members {
		ids = append(ids, m.UserID)
	}
	if in.Members != nil {
		var err error
		if ids, err = s.spaceMemberIDs(r.Context(), u, in.Members); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	if sp.Kind == "partner" && len(ids) != 2 {
		writeErr(w, http.StatusBadRequest, "a partner space is you and one other person")
		return
	}
	if err := s.store.SaveSpace(r.Context(), sp, ids); err != nil {
		s.fail(w, err, "save space")
		return
	}
	s.spaceChanged(r.Context(), sp.ID, "changed")
	saved, _ := s.store.GetSpace(r.Context(), sp.ID)
	writeJSON(w, http.StatusOK, spaceView(*saved))
}

// handleLeaveSpace: POST /api/v1/me/spaces/{id}/leave
func (s *Server) handleLeaveSpace(w http.ResponseWriter, r *http.Request) {
	u := s.spacesPerson(w, r)
	if u == nil {
		return
	}
	sp := s.mySpace(w, r, u)
	if sp == nil {
		return
	}
	if err := s.store.LeaveSpace(r.Context(), sp.ID, u.ID); err != nil {
		s.fail(w, err, "leave space")
		return
	}
	s.spaceChanged(r.Context(), sp.ID, "left")
	w.WriteHeader(http.StatusNoContent)
}

// handleDeleteSpace: DELETE /api/v1/me/spaces/{id} — whoever made it, or an admin.
func (s *Server) handleDeleteSpace(w http.ResponseWriter, r *http.Request) {
	u := s.spacesPerson(w, r)
	if u == nil {
		return
	}
	sp := s.mySpace(w, r, u)
	if sp == nil {
		return
	}
	if !canManageSpace(principalFrom(r.Context()), sp) {
		writeErr(w, http.StatusForbidden, "only the person who made this space can delete it; you can leave it")
		return
	}
	if err := s.store.DeleteSpace(r.Context(), sp.ID); err != nil {
		s.fail(w, err, "delete space")
		return
	}
	s.spaceChanged(r.Context(), sp.ID, "deleted")
	w.WriteHeader(http.StatusNoContent)
}

// spaceChanged tells apps to read spaces again (they cache them briefly).
func (s *Server) spaceChanged(ctx context.Context, id int64, what string) {
	if s.hub == nil {
		return
	}
	_ = s.hub.Publish(ctx, &store.Event{Topic: "core.space.changed", Source: "core", Subject: "space:" + strconv.FormatInt(id, 10),
		Payload: mustJSON(map[string]any{"space": "space:" + strconv.FormatInt(id, 10), "change": what})})
}
