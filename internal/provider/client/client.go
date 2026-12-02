// Copyright (c) 2026 Caputchin
// SPDX-License-Identifier: MPL-2.0

// Package client implements the HTTP transport every resource and data source
// uses to talk to the Caputchin management API.
package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"sort"
	"strings"
	"time"
)

// Client is the typed HTTP client every resource and data source uses to talk
// to the Caputchin management API. It threads the PAT through every request
// and surfaces error codes verbatim so callers can grep for the same kebab-case
// strings the routes emit.
type Client struct {
	endpoint string
	token    string
	ua       string
	http     *http.Client
}

// NewClient constructs a Client. The version string lands in the User-Agent so
// server-side telemetry can correlate provider versions to behavior.
func NewClient(endpoint, token, version string) *Client {
	return &Client{
		endpoint: strings.TrimRight(endpoint, "/"),
		token:    token,
		ua:       fmt.Sprintf("terraform-provider-caputchin/%s", version),
		http: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

// APIError is the structured error returned when the API responds with a
// non-2xx status. The Code field carries the kebab-case error vocabulary the
// routes emit (e.g. "missing-name", "cap-pool-at-capacity"); callers may
// inspect it to branch on specific conditions when needed.
type APIError struct {
	Status int
	Code   string
	Body   string
}

func (e *APIError) Error() string {
	if e.Code != "" {
		return fmt.Sprintf("caputchin api error: status=%d code=%s", e.Status, e.Code)
	}
	return fmt.Sprintf("caputchin api error: status=%d body=%s", e.Status, e.Body)
}

// IsNotFound reports whether the error represents a 404 response.
func IsNotFound(err error) bool {
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		return apiErr.Status == http.StatusNotFound
	}
	return false
}

// Get issues a GET request and decodes the JSON response into out.
func (c *Client) Get(ctx context.Context, path string, out any) error {
	return c.do(ctx, http.MethodGet, path, nil, out)
}

// Post issues a POST request with a JSON body and decodes the response.
func (c *Client) Post(ctx context.Context, path string, in, out any) error {
	return c.do(ctx, http.MethodPost, path, in, out)
}

// Patch issues a PATCH request with a JSON body and decodes the response.
func (c *Client) Patch(ctx context.Context, path string, in, out any) error {
	return c.do(ctx, http.MethodPatch, path, in, out)
}

// Put issues a PUT request with a JSON body and decodes the response.
func (c *Client) Put(ctx context.Context, path string, in, out any) error {
	return c.do(ctx, http.MethodPut, path, in, out)
}

// Delete issues a DELETE request. The response body is discarded.
func (c *Client) Delete(ctx context.Context, path string) error {
	return c.do(ctx, http.MethodDelete, path, nil, nil)
}

// MultipartFile is one file part of a multipart/form-data upload.
// ContentType, when set, becomes the part's Content-Type (routes that check
// the file's MIME type read it from there); empty sends
// application/octet-stream.
type MultipartFile struct {
	FieldName   string
	Filename    string
	ContentType string
	Bytes       []byte
}

// PutMultipart issues a PUT request with multipart/form-data body and decodes
// the JSON response. Used by the custom-game run-artifact resource (P13) where
// the management endpoint accepts run.js + optional wasm/js modules as named
// file parts.
func (c *Client) PutMultipart(ctx context.Context, path string, parts []MultipartFile, out any) error {
	return c.doMultipart(ctx, http.MethodPut, path, nil, parts, out)
}

// PostMultipart issues a POST request with a multipart/form-data body of text
// fields plus file parts and decodes the JSON response. Used by the preset
// asset upload resource, whose route reads axis / preset_name / field_key /
// kind as form fields next to the `file` part.
func (c *Client) PostMultipart(ctx context.Context, path string, fields map[string]string, parts []MultipartFile, out any) error {
	return c.doMultipart(ctx, http.MethodPost, path, fields, parts, out)
}

func (c *Client) doMultipart(ctx context.Context, method, path string, fields map[string]string, parts []MultipartFile, out any) error {
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	names := make([]string, 0, len(fields))
	for k := range fields {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, k := range names {
		if err := w.WriteField(k, fields[k]); err != nil {
			return fmt.Errorf("multipart write field: %w", err)
		}
	}
	for _, p := range parts {
		fw, err := createFilePart(w, p)
		if err != nil {
			return fmt.Errorf("multipart create form file: %w", err)
		}
		if _, err := fw.Write(p.Bytes); err != nil {
			return fmt.Errorf("multipart write bytes: %w", err)
		}
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("multipart close: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.endpoint+path, &body)
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("User-Agent", c.ua)
	req.Header.Set("Content-Type", w.FormDataContentType())

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("http call: %w", err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("read response: %w", err)
	}
	if resp.StatusCode >= 400 {
		return &APIError{Status: resp.StatusCode, Code: extractErrorCode(raw), Body: string(raw)}
	}
	if out == nil || len(raw) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("decode response: %w", err)
	}
	return nil
}

// createFilePart is multipart.Writer.CreateFormFile with a caller-chosen
// Content-Type (CreateFormFile always sends application/octet-stream).
func createFilePart(w *multipart.Writer, p MultipartFile) (io.Writer, error) {
	if p.ContentType == "" {
		return w.CreateFormFile(p.FieldName, p.Filename)
	}
	h := make(textproto.MIMEHeader)
	h.Set("Content-Disposition", fmt.Sprintf(`form-data; name="%s"; filename="%s"`, quoteEscaper.Replace(p.FieldName), quoteEscaper.Replace(p.Filename)))
	h.Set("Content-Type", p.ContentType)
	return w.CreatePart(h)
}

// quoteEscaper matches the escaping mime/multipart applies to form-data
// names and filenames.
var quoteEscaper = strings.NewReplacer("\\", "\\\\", `"`, "\\\"")

// PublicStatus issues an unauthenticated HEAD request to an absolute URL
// outside the management API (e.g. an uploaded asset's public URL) and
// returns the status code. The management token is never sent.
func (c *Client) PublicStatus(ctx context.Context, rawURL string) (int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, rawURL, nil)
	if err != nil {
		return 0, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("User-Agent", c.ua)
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, fmt.Errorf("http call: %w", err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	return resp.StatusCode, nil
}

func (c *Client) do(ctx context.Context, method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		buf, err := json.Marshal(in)
		if err != nil {
			return fmt.Errorf("marshal request: %w", err)
		}
		body = bytes.NewReader(buf)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.endpoint+path, body)
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("User-Agent", c.ua)
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("http call: %w", err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("read response: %w", err)
	}

	if resp.StatusCode >= 400 {
		return &APIError{Status: resp.StatusCode, Code: extractErrorCode(raw), Body: string(raw)}
	}

	if out == nil || len(raw) == 0 {
		return nil
	}

	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("decode response: %w", err)
	}
	return nil
}

// extractErrorCode pulls the kebab-case error vocabulary out of the JSON
// envelopes the management API emits. Routes return one of two shapes:
//
//	{"error": "missing-name"}
//	{"code": "missing-name"}
//
// We accept either. An empty string is returned when neither key is present.
func extractErrorCode(raw []byte) string {
	var env struct {
		Error string `json:"error"`
		Code  string `json:"code"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return ""
	}
	if env.Error != "" {
		return env.Error
	}
	return env.Code
}
