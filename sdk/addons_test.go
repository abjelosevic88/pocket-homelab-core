package sdk

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAddons(t *testing.T) {
	var gotEnable *bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer app-tok" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/api/v1/apps/self/addons/immich":
			if r.Method == http.MethodPost {
				var in struct{ Enable *bool }
				json.NewDecoder(r.Body).Decode(&in)
				gotEnable = in.Enable
				w.WriteHeader(http.StatusAccepted)
				w.Write([]byte(`{"addon":"immich","state":"installing","message":"Switching on immich"}`))
				return
			}
			w.Write([]byte(`{"addon":"immich","state":"ready","message":"immich is on"}`))
		case "/api/v1/apps/self/addons/ml":
			w.WriteHeader(http.StatusNotFound)
			w.Write([]byte(`{"error":"no add-on ml","addon":"ml","state":"absent"}`))
		case "/api/v1/apps/self/addons/busy":
			w.WriteHeader(http.StatusConflict)
			w.Write([]byte(`{"error":"something else is being done","addon":"busy","state":"failed","message":"something else is being done"}`))
		default: // a Core without the routes
			w.WriteHeader(http.StatusNotFound)
			w.Write([]byte(`{"error":"not found"}`))
		}
	}))
	defer srv.Close()
	c := New(srv.URL, Options{Token: "app-tok"})
	ctx := context.Background()

	st, err := c.RequestAddon(ctx, "immich", true)
	if err != nil || st.State != "installing" || st.Addon != "immich" || gotEnable == nil || !*gotEnable {
		t.Fatalf("request: %+v %v", st, err)
	}
	if st, err = c.AddonStatus(ctx, "immich"); err != nil || st.State != "ready" {
		t.Fatalf("status: %+v %v", st, err)
	}
	if _, err = c.AddonStatus(ctx, "ml"); !errors.Is(err, ErrUnknownAddon) {
		t.Fatalf("unknown: %v", err)
	}
	if st, err = c.RequestAddon(ctx, "busy", false); err == nil || st == nil || st.State != "failed" {
		t.Fatalf("refused: %+v %v", st, err)
	}
	if _, err = c.AddonStatus(ctx, "x"); !errors.Is(err, ErrAddonsUnsupported) {
		t.Fatalf("old core: %v", err)
	}
	if _, err = New("", Options{}).AddonStatus(ctx, "immich"); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("unconfigured: %v", err)
	}
}
