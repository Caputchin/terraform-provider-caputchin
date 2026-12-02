// Copyright (c) 2026 Caputchin
// SPDX-License-Identifier: MPL-2.0

package whitelabel

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/caputchin/terraform-provider-caputchin/internal/provider/client"
)

func TestAssetUploadPath(t *testing.T) {
	cases := []struct {
		name  string
		troop types.String
		site  types.String
		game  types.String
		want  string
	}{
		{"troop widget shell", ts("troop_1"), types.StringNull(), types.StringNull(), "/v1/management/troops/troop_1/white-label/upload"},
		{"site widget shell", types.StringNull(), ts("site_1"), types.StringNull(), "/v1/management/sites/site_1/white-label/upload"},
		{"troop game", ts("troop_1"), types.StringNull(), ts("caputchin/games/leaf"), "/v1/management/troops/troop_1/game-customization/upload?game=caputchin%2Fgames%2Fleaf"},
		{"site game", types.StringNull(), ts("site_1"), ts("caputchin/games/leaf"), "/v1/management/sites/site_1/game-customization/upload?game=caputchin%2Fgames%2Fleaf"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := assetUploadPath(c.troop, c.site, c.game); got != c.want {
				t.Errorf("assetUploadPath = %q, want %q", got, c.want)
			}
		})
	}
}

func TestAssetContentType(t *testing.T) {
	m := func(path, ct string) assetModel {
		v := types.StringNull()
		if ct != "" {
			v = ts(ct)
		}
		return assetModel{FilePath: ts(path), ContentType: v}
	}
	cases := []struct {
		name string
		in   assetModel
		want string
	}{
		{"png from extension", m("assets/logo.png", ""), "image/png"},
		{"upper-case extension", m("LOGO.JPG", ""), "image/jpeg"},
		{"svg", m("a/b/mark.svg", ""), "image/svg+xml"},
		{"audio", m("chime.mp3", ""), "audio/mpeg"},
		{"video", m("intro.webm", ""), "video/webm"},
		{"explicit wins over extension", m("logo.png", "image/webp"), "image/webp"},
		{"unknown extension", m("logo.bmp", ""), ""},
		{"no extension", m("logo", ""), ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := assetContentType(c.in); got != c.want {
				t.Errorf("assetContentType = %q, want %q", got, c.want)
			}
		})
	}
}

// The upload route reads axis / preset_name / field_key / kind as form fields
// and validates the `file` part's own Content-Type against kind, so the part
// must carry the real MIME type, not application/octet-stream.
func TestAssetUpload_WireContract(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("expected POST, got %s", r.Method)
		}
		if r.URL.Path != "/v1/management/sites/site_1/game-customization/upload" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		if r.URL.Query().Get("game") != "caputchin/games/leaf" {
			t.Errorf("expected game=caputchin/games/leaf, got %q", r.URL.Query().Get("game"))
		}
		if r.Header.Get("Authorization") != "Bearer cpt_pat_test" {
			t.Errorf("expected bearer token, got %q", r.Header.Get("Authorization"))
		}
		if err := r.ParseMultipartForm(10 << 20); err != nil {
			t.Fatalf("parse multipart: %v", err)
		}
		for k, want := range map[string]string{"axis": "skin", "preset_name": "forest", "field_key": "background", "kind": "image"} {
			if got := r.FormValue(k); got != want {
				t.Errorf("field %s = %q, want %q", k, got, want)
			}
		}
		files := r.MultipartForm.File["file"]
		if len(files) != 1 {
			t.Fatalf("expected one file part, got %d", len(files))
		}
		if files[0].Filename != "forest.webp" {
			t.Errorf("filename = %q, want forest.webp", files[0].Filename)
		}
		if ct := files[0].Header.Get("Content-Type"); ct != "image/webp" {
			t.Errorf("file part content-type = %q, want image/webp", ct)
		}
		f, _ := files[0].Open()
		b, _ := io.ReadAll(f)
		if string(b) != "RIFFwebp" {
			t.Errorf("file bytes = %q", b)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"url":        "https://assets.example/game/site_1/x/forest.webp",
			"object_key": "game/site_1/x/forest.webp",
		})
	}))
	t.Cleanup(srv.Close)

	c := client.NewClient(srv.URL, "cpt_pat_test", "test")
	fields := map[string]string{"axis": "skin", "preset_name": "forest", "field_key": "background", "kind": "image"}
	parts := []client.MultipartFile{{FieldName: "file", Filename: "forest.webp", ContentType: "image/webp", Bytes: []byte("RIFFwebp")}}
	var out assetUploadWire
	if err := c.PostMultipart(context.Background(), assetUploadPath(types.StringNull(), ts("site_1"), ts("caputchin/games/leaf")), fields, parts, &out); err != nil {
		t.Fatalf("multipart post: %v", err)
	}
	if out.URL != "https://assets.example/game/site_1/x/forest.webp" || out.ObjectKey != "game/site_1/x/forest.webp" {
		t.Errorf("decoded response wrong: %+v", out)
	}
}

// The Read drift check hits the public asset URL, which is not the API: it
// must be a HEAD and must never carry the management token.
func TestPublicStatus_HeadWithoutToken(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodHead {
			t.Errorf("expected HEAD, got %s", r.Method)
		}
		if r.Header.Get("Authorization") != "" {
			t.Errorf("management token leaked to the public URL")
		}
		if r.URL.Path == "/gone.png" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)

	c := client.NewClient("https://api.invalid", "cpt_pat_test", "test")
	if got, err := c.PublicStatus(context.Background(), srv.URL+"/logo.png"); err != nil || got != http.StatusOK {
		t.Errorf("PublicStatus(present) = %d, %v; want 200", got, err)
	}
	if got, err := c.PublicStatus(context.Background(), srv.URL+"/gone.png"); err != nil || got != http.StatusNotFound {
		t.Errorf("PublicStatus(gone) = %d, %v; want 404", got, err)
	}
}

func TestCustomizationPath(t *testing.T) {
	if got := customizationPath(ts("troop_1"), types.StringNull(), ts("caputchin/games/leaf")); got != "/v1/management/troops/troop_1/game-customization/customization?game=caputchin%2Fgames%2Fleaf" {
		t.Errorf("customizationPath troop = %q", got)
	}
	if got := customizationPath(types.StringNull(), ts("site_1"), ts("customer/my-game")); got != "/v1/management/sites/site_1/game-customization/customization?game=customer%2Fmy-game" {
		t.Errorf("customizationPath site = %q", got)
	}
}

func TestCustomizationRead_DecodesMarketplaceAndCustom(t *testing.T) {
	marketplace := `{"game":{"id":"caputchin/games/leaf","is_marketplace":true,"affected_site_count":3,
		"manifest_url":"https://cdn.example/caputchin.json","manifest_error":null,
		"axes":{"skin":{"bundled":{"dark":{"_theme":"dark"}},"schema":{"fields":[]},"troop":{},"site":{}}},
		"run_artifact":null,"pinned_version_id":"v_1","auto_update":true,"update_available":false}}`
	custom := `{"game":{"id":"customer/my-game","is_marketplace":false,"affected_site_count":1,
		"manifest_url":null,"manifest_error":null,
		"axes":{"skin":{"bundled":null,"schema":null,"troop":{},"site":{}}},
		"run_artifact":{"version_hash":"abc","self_check_ok":true},
		"pinned_version_id":null,"auto_update":false,"update_available":false}}`

	var env customizationEnvelope
	if err := json.Unmarshal([]byte(marketplace), &env); err != nil {
		t.Fatalf("decode marketplace: %v", err)
	}
	cfg := customizationModel{TroopID: ts("troop_1"), SiteID: types.StringNull(), GameID: ts("caputchin/games/leaf")}
	m := customizationFromWire(cfg, env.Game)
	if !m.IsMarketplace.ValueBool() || m.AffectedSiteCount.ValueInt64() != 3 || m.ManifestURL.ValueString() != "https://cdn.example/caputchin.json" {
		t.Errorf("marketplace scalars wrong: %+v", m)
	}
	if !m.ManifestError.IsNull() || !m.RunArtifact.IsNull() {
		t.Errorf("expected null manifest_error and run_artifact, got %v / %v", m.ManifestError, m.RunArtifact)
	}
	if m.PinnedVersionID.ValueString() != "v_1" || !m.AutoUpdate.ValueBool() || m.UpdateAvailable.ValueBool() {
		t.Errorf("install state wrong: %+v", m)
	}
	var axes map[string]map[string]any
	if err := json.Unmarshal([]byte(m.Axes.ValueString()), &axes); err != nil {
		t.Fatalf("axes not JSON: %v", err)
	}
	if _, ok := axes["skin"]["bundled"].(map[string]any)["dark"]; !ok {
		t.Errorf("axes lost the bundled preset: %s", m.Axes.ValueString())
	}
	if m.TroopID.ValueString() != "troop_1" || m.GameID.ValueString() != "caputchin/games/leaf" {
		t.Errorf("configured scope not kept: %+v", m)
	}

	env = customizationEnvelope{}
	if err := json.Unmarshal([]byte(custom), &env); err != nil {
		t.Fatalf("decode custom: %v", err)
	}
	m = customizationFromWire(cfg, env.Game)
	if m.IsMarketplace.ValueBool() || !m.ManifestURL.IsNull() || !m.PinnedVersionID.IsNull() {
		t.Errorf("custom scalars wrong: %+v", m)
	}
	if m.RunArtifact.IsNull() || m.RunArtifact.ValueString() != `{"version_hash":"abc","self_check_ok":true}` {
		t.Errorf("run_artifact = %v", m.RunArtifact)
	}
}

// Read drops the asset from state only when the public url proves the file
// is gone (404 / 410); any other status keeps it, and a network failure is an
// error the Read turns into a warning while keeping state.
func TestAssetGone(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ok.png":
			w.WriteHeader(http.StatusOK)
		case "/missing.png":
			w.WriteHeader(http.StatusNotFound)
		case "/gone.png":
			w.WriteHeader(http.StatusGone)
		case "/forbidden.png":
			w.WriteHeader(http.StatusForbidden)
		default:
			w.WriteHeader(http.StatusInternalServerError)
		}
	}))
	t.Cleanup(srv.Close)
	c := client.NewClient("https://api.invalid", "cpt_pat_test", "test")

	cases := []struct {
		path string
		gone bool
	}{
		{"/ok.png", false},
		{"/missing.png", true},
		{"/gone.png", true},
		{"/forbidden.png", false},
		{"/error.png", false},
	}
	for _, tc := range cases {
		t.Run(tc.path, func(t *testing.T) {
			got, err := assetGone(context.Background(), c, srv.URL+tc.path)
			if err != nil {
				t.Fatalf("assetGone: %v", err)
			}
			if got != tc.gone {
				t.Errorf("assetGone = %v, want %v", got, tc.gone)
			}
		})
	}

	closed := httptest.NewServer(http.NotFoundHandler())
	closedURL := closed.URL + "/logo.png"
	closed.Close()
	if gone, err := assetGone(context.Background(), c, closedURL); err == nil || gone {
		t.Errorf("assetGone(unreachable) = %v, %v; want false and an error", gone, err)
	}
}

// upload refuses before any request when it can't name the content type or
// read the file.
func TestAssetUpload_LocalErrors(t *testing.T) {
	r := &assetResource{}
	dir := t.TempDir()

	var diags diag.Diagnostics
	m := assetModel{FilePath: ts(filepath.Join(dir, "logo.bmp")), ContentType: types.StringNull()}
	r.upload(context.Background(), &m, &diags)
	if !diags.HasError() || diags.Errors()[0].Summary() != "white-label-asset-unknown-content-type" {
		t.Errorf("unknown extension: got %v", diags)
	}

	diags = nil
	m = assetModel{FilePath: ts(filepath.Join(dir, "missing.png")), ContentType: types.StringNull()}
	r.upload(context.Background(), &m, &diags)
	if !diags.HasError() || diags.Errors()[0].Summary() != "white-label-asset-read-file-failed" {
		t.Errorf("missing file: got %v", diags)
	}
	if !m.URL.IsNull() {
		t.Errorf("url set after a failed upload: %v", m.URL)
	}
}
