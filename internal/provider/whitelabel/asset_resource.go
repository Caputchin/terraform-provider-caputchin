// Copyright (c) 2026 Caputchin
// SPDX-License-Identifier: MPL-2.0

package whitelabel

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/resourcevalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/caputchin/terraform-provider-caputchin/internal/provider/client"
)

var (
	_ resource.Resource                     = (*assetResource)(nil)
	_ resource.ResourceWithConfigure        = (*assetResource)(nil)
	_ resource.ResourceWithConfigValidators = (*assetResource)(nil)
)

// NewAssetResource is the factory for caputchin_white_label_asset: one
// uploaded image / audio / video file for a preset field (POST
// white-label/upload, or game-customization/upload?game= when game_id is
// set). The upload is immutable and the API has no asset delete, so every
// input forces a new upload and Delete only forgets the url; the platform
// frees the object once no preset references it (ADR-0063).
func NewAssetResource() resource.Resource {
	return &assetResource{}
}

type assetResource struct {
	client *client.Client
}

type assetModel struct {
	ID          types.String `tfsdk:"id"`
	TroopID     types.String `tfsdk:"troop_id"`
	SiteID      types.String `tfsdk:"site_id"`
	GameID      types.String `tfsdk:"game_id"`
	Axis        types.String `tfsdk:"axis"`
	PresetName  types.String `tfsdk:"preset_name"`
	FieldKey    types.String `tfsdk:"field_key"`
	Kind        types.String `tfsdk:"kind"`
	FilePath    types.String `tfsdk:"file_path"`
	ContentType types.String `tfsdk:"content_type"`
	SourceHash  types.String `tfsdk:"source_hash"`
	URL         types.String `tfsdk:"url"`
	ObjectKey   types.String `tfsdk:"object_key"`
}

// assetUploadWire mirrors the upload route's `{ url, object_key }` body.
type assetUploadWire struct {
	URL       string `json:"url"`
	ObjectKey string `json:"object_key"`
}

// assetContentTypes maps file extensions to the MIME types the upload route
// accepts (customer-assets/upload.ts allow-lists). Kept local rather than
// mime.TypeByExtension, whose answers depend on the host's mime.types files.
var assetContentTypes = map[string]string{
	".png":  "image/png",
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".webp": "image/webp",
	".svg":  "image/svg+xml",
	".gif":  "image/gif",
	".mp3":  "audio/mpeg",
	".ogg":  "audio/ogg",
	".wav":  "audio/wav",
	".mp4":  "video/mp4",
	".webm": "video/webm",
}

// assetUploadPath builds the upload endpoint: widget shell without a game,
// game customization with the game id as a query param.
func assetUploadPath(troopID, siteID, gameID types.String) string {
	scope, id := scopeSegment(troopID, siteID)
	if isSet(gameID) {
		q := url.Values{}
		q.Set("game", gameID.ValueString())
		return fmt.Sprintf("/v1/management/%s/%s/game-customization/upload?%s", scope, id, q.Encode())
	}
	return fmt.Sprintf("/v1/management/%s/%s/white-label/upload", scope, id)
}

// assetContentType returns the configured content_type, else the one implied
// by the file extension, else "".
func assetContentType(m assetModel) string {
	if isSet(m.ContentType) {
		return m.ContentType.ValueString()
	}
	return assetContentTypes[strings.ToLower(filepath.Ext(m.FilePath.ValueString()))]
}

func (r *assetResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_white_label_asset"
}

func (r *assetResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Uploads one image, audio or video file (2 MB max) for a white-label or game preset field and returns its public `url`, to put in that field's value in `caputchin_white_label_preset`. Set exactly one of `troop_id` / `site_id`. Omit `game_id` for a widget-shell asset (Apex tier); set it for a game asset (configuration = Solo+, skin/locale = Alpha+). Allowed types: PNG, JPEG, WebP, SVG, GIF, MP3, OGG, WAV, MP4, WebM.\n\nEvery argument forces a new upload; an upload is never changed in place. The platform deletes an uploaded file once no preset references it (immediately when a preset swaps it out, else after 24 hours), so reference `url` in a preset. When the file is gone the next plan uploads it again. Destroying the resource only forgets the url: the API has no delete for an upload, and the platform removes the file itself once no preset uses it.\n\nDrift detection: the resource never reads the local file at plan time, so a file edit alone won't trigger an upload. Pass `source_hash = filesha256(var.logo_path)` so a content change plans a new upload. Not importable.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description:   "The uploaded file's object key.",
				Computed:      true,
				PlanModifiers: useStateForUnknown(),
			},
			"troop_id": schema.StringAttribute{
				Description:   "Troop id for a troop-wide preset's asset. Exactly one of `troop_id` / `site_id` is required. Forces a new upload.",
				Optional:      true,
				PlanModifiers: requiresReplace(),
			},
			"site_id": schema.StringAttribute{
				Description:   "Site id for a per-site preset's asset. Exactly one of `troop_id` / `site_id` is required. Forces a new upload.",
				Optional:      true,
				PlanModifiers: requiresReplace(),
			},
			"game_id": schema.StringAttribute{
				Description:   "Game id (e.g. `caputchin/games/leaf`) for a game preset's asset. Omit for a widget-shell (white-label) asset. Forces a new upload.",
				Optional:      true,
				PlanModifiers: requiresReplace(),
			},
			"axis": schema.StringAttribute{
				Description: "Axis of the preset the asset is for: `locale`, `skin`, or `configuration`. Forces a new upload.",
				Required:    true,
				Validators: []validator.String{
					stringvalidator.OneOf("locale", "skin", "configuration"),
				},
				PlanModifiers: requiresReplace(),
			},
			"preset_name": schema.StringAttribute{
				Description:   "Name of the preset the asset is for. Forces a new upload.",
				Required:      true,
				Validators:    []validator.String{stringvalidator.LengthAtLeast(1)},
				PlanModifiers: requiresReplace(),
			},
			"field_key": schema.StringAttribute{
				Description:   "Schema field key the asset fills, e.g. `logo`. Forces a new upload.",
				Required:      true,
				Validators:    []validator.String{stringvalidator.LengthAtLeast(1)},
				PlanModifiers: requiresReplace(),
			},
			"kind": schema.StringAttribute{
				Description: "Asset kind: `image`, `audio` or `video`; must match the content type. Forces a new upload.",
				Required:    true,
				Validators: []validator.String{
					stringvalidator.OneOf("image", "audio", "video"),
				},
				PlanModifiers: requiresReplace(),
			},
			"file_path": schema.StringAttribute{
				Description:   "Local path of the file to upload. Its basename is sent as the file name. Forces a new upload.",
				Required:      true,
				PlanModifiers: requiresReplace(),
			},
			"content_type": schema.StringAttribute{
				Description:   "MIME type of the file, e.g. `image/png`. Defaults to the type implied by the `file_path` extension (`.png`, `.jpg`/`.jpeg`, `.webp`, `.svg`, `.gif`, `.mp3`, `.ogg`, `.wav`, `.mp4`, `.webm`); required for any other extension. Forces a new upload.",
				Optional:      true,
				PlanModifiers: requiresReplace(),
			},
			"source_hash": schema.StringAttribute{
				Description:   "Optional caller-computed drift signal; a change forces a new upload. Recommended: `filesha256(<file_path>)`.",
				Optional:      true,
				PlanModifiers: requiresReplace(),
			},
			"url": schema.StringAttribute{
				Description:   "Public URL of the uploaded file, to use as the preset field's value.",
				Computed:      true,
				PlanModifiers: useStateForUnknown(),
			},
			"object_key": schema.StringAttribute{
				Description:   "Storage key of the uploaded file.",
				Computed:      true,
				PlanModifiers: useStateForUnknown(),
			},
		},
	}
}

func (r *assetResource) ConfigValidators(_ context.Context) []resource.ConfigValidator {
	return []resource.ConfigValidator{
		resourcevalidator.ExactlyOneOf(path.MatchRoot("troop_id"), path.MatchRoot("site_id")),
	}
}

func (r *assetResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	c, ok := req.ProviderData.(*client.Client)
	if !ok {
		resp.Diagnostics.AddError("unexpected-provider-data", fmt.Sprintf("Expected *client.Client, got %T. This is a provider bug.", req.ProviderData))
		return
	}
	r.client = c
}

func (r *assetResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan assetModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	r.upload(ctx, &plan, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

// Read checks the public url without the token. A 404 or 410 means the
// platform removed the file (no preset referenced it), so the resource
// leaves state and the next apply uploads it again. Any other answer, or a
// network failure, keeps state: the file may well still be there.
func (r *assetResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state assetModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	gone, err := assetGone(ctx, r.client, state.URL.ValueString())
	if err != nil {
		resp.Diagnostics.AddWarning("white-label-asset-check-failed", fmt.Sprintf("Couldn't check %s: %s. Keeping the asset in state.", state.URL.ValueString(), err))
		return
	}
	if gone {
		resp.State.RemoveResource(ctx)
	}
}

// assetGone reports whether the public url answers 404 or 410. Any other
// status is not proof the file is gone; a network failure is returned as err.
func assetGone(ctx context.Context, c *client.Client, assetURL string) (bool, error) {
	status, err := c.PublicStatus(ctx, assetURL)
	if err != nil {
		return false, err
	}
	return status == http.StatusNotFound || status == http.StatusGone, nil
}

// Update is never reached with a real change (every argument forces a new
// upload); it only carries the plan forward.
func (r *assetResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan assetModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

// Delete forgets the url. There is no delete route for an upload: the
// platform's reaper frees the object once no preset references it.
func (r *assetResource) Delete(_ context.Context, _ resource.DeleteRequest, _ *resource.DeleteResponse) {
}

func (r *assetResource) upload(ctx context.Context, m *assetModel, diags *diag.Diagnostics) {
	contentType := assetContentType(*m)
	if contentType == "" {
		diags.AddAttributeError(path.Root("content_type"), "white-label-asset-unknown-content-type",
			fmt.Sprintf("Can't tell the content type of %q from its extension; set content_type.", m.FilePath.ValueString()))
		return
	}
	bytes, err := os.ReadFile(m.FilePath.ValueString())
	if err != nil {
		diags.AddError("white-label-asset-read-file-failed", fmt.Sprintf("Couldn't read file_path %q: %s", m.FilePath.ValueString(), err))
		return
	}
	fields := map[string]string{
		"axis":        m.Axis.ValueString(),
		"preset_name": m.PresetName.ValueString(),
		"field_key":   m.FieldKey.ValueString(),
		"kind":        m.Kind.ValueString(),
	}
	parts := []client.MultipartFile{{
		FieldName:   "file",
		Filename:    filepath.Base(m.FilePath.ValueString()),
		ContentType: contentType,
		Bytes:       bytes,
	}}
	var out assetUploadWire
	if err := r.client.PostMultipart(ctx, assetUploadPath(m.TroopID, m.SiteID, m.GameID), fields, parts, &out); err != nil {
		diags.AddError("white-label-asset-upload-failed", err.Error())
		return
	}
	m.URL = types.StringValue(out.URL)
	m.ObjectKey = types.StringValue(out.ObjectKey)
	m.ID = types.StringValue(out.ObjectKey)
}
