package postgres_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"testing"

	"runeterra-wiki/internal/httpapi"
	"runeterra-wiki/internal/localmedia"
	"runeterra-wiki/internal/postgres"
	"runeterra-wiki/internal/usecase"
)

func TestEditorialHTTPWorkflow(t *testing.T) {
	pool := integrationPool(t)
	applySQL(t, pool, "migrations", "0001_init.sql")
	applySQL(t, pool, "migrations", "0002_article_media_lookup.sql")
	applySQL(t, pool, "migrations", "0003_auth.sql")
	applySQL(t, pool, "migrations", "0004_character_profile.sql")
	applySQL(t, pool, "demo.sql")
	store := postgres.New(pool)
	auth := usecase.NewAuth(store)
	const editorPassword = "editor-test-password"
	const moderatorPassword = "moderator-test-password"
	if err := auth.InitAccounts(t.Context(), editorPassword, moderatorPassword); err != nil {
		t.Fatal(err)
	}
	// Running the setup again keeps the existing accounts and credentials.
	if err := auth.InitAccounts(t.Context(), "other-editor-password", "other-moderator-password"); err != nil {
		t.Fatal(err)
	}
	images, err := localmedia.NewImages(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { images.Close() })
	mux := http.NewServeMux()
	httpapi.RegisterPublic(mux, usecase.NewPublic(store), images)
	httpapi.RegisterEditorial(mux, usecase.NewEditorial(store), auth, images, false)
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	editor := newSessionClient(t, server.URL)
	moderator := newSessionClient(t, server.URL)
	anonymous := newSessionClient(t, server.URL)
	const articles = "/api/editorial/articles"
	anonymous.json(http.MethodGet, articles, "", 401, nil)
	editor.json(http.MethodPost, "/api/auth/login", `{"username":"editor","password":"wrong"}`, 401, nil)
	cookies := editor.json(http.MethodPost, "/api/auth/login",
		fmt.Sprintf(`{"username":"editor","password":%q}`, editorPassword), 200, nil).Cookies()
	if len(cookies) != 1 || !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteStrictMode {
		t.Fatalf("invalid session cookie attributes")
	}
	moderator.json(http.MethodPost, "/api/auth/login",
		fmt.Sprintf(`{"username":"moderator","password":%q}`, moderatorPassword), 200, nil)

	type resourceID struct {
		ID int64 `json:"id"`
	}
	var region, video, illustration resourceID
	editor.json(http.MethodGet, "/api/editorial/references/demacia", "", 200, &region)
	editor.json(http.MethodPost, "/api/editorial/media/youtube", `{"url":"https://youtu.be/aR-KAldshAE"}`, 200, &video)

	var upload bytes.Buffer
	form := multipart.NewWriter(&upload)
	part, err := form.CreateFormFile("file", "map.png")
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(part, image.NewGray(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	_, payload := editor.do(http.MethodPost, "/api/editorial/media/images", form.FormDataContentType(), &upload, "", 201)
	decodeResponse(t, payload, &illustration)

	draftBody := fmt.Sprintf(`{"kind":"location","slug":"editorial-http-location","title":"New location","region_id":%d,
		"marker":{"x":0.5,"y":0.5},"media":[{"media_id":%d},{"media_id":%d,"position":1}]}`, region.ID, illustration.ID, video.ID)
	moderator.json(http.MethodPost, articles, draftBody, 403, nil)
	editor.do(http.MethodPost, articles, "application/json", strings.NewReader(draftBody), "https://other.example", 403)

	type article struct {
		ID         int64  `json:"id"`
		Revision   int64  `json:"revision"`
		Status     string `json:"status"`
		ReviewNote string `json:"review_note"`
	}
	var draft article
	editor.json(http.MethodPost, articles, draftBody, 201, &draft)
	if draft.ID <= 0 || draft.Revision != 1 || draft.Status != "draft" {
		t.Fatalf("invalid new draft: %+v", draft)
	}
	path := fmt.Sprintf("%s/%d", articles, draft.ID)
	const publicURL = "/api/articles/editorial-http-location"
	imageURL := fmt.Sprintf("/api/media/%d", illustration.ID)
	privateImage := fmt.Sprintf("%s/media/%d/file", path, illustration.ID)
	anonymous.json(http.MethodGet, publicURL, "", 404, nil)
	anonymous.json(http.MethodGet, imageURL, "", 404, nil)
	anonymous.json(http.MethodGet, privateImage, "", 401, nil)
	moderator.json(http.MethodGet, privateImage, "", 404, nil)
	_, draftBytes := editor.do(http.MethodGet, privateImage, "", nil, "", 200)
	if !bytes.Contains(draftBytes, []byte("PNG")) {
		t.Fatal("draft image preview did not return a PNG")
	}
	editor.json(http.MethodPost, path+"/publish", revisionBody(draft.Revision), 403, nil)
	editor.json(http.MethodPost, path+"/submit", revisionBody(draft.Revision), 204, nil)
	editor.json(http.MethodGet, privateImage, "", 404, nil)
	reviewResponse, reviewBytes := moderator.do(http.MethodGet, privateImage, "", nil, "", 200)
	if !bytes.Equal(draftBytes, reviewBytes) || reviewResponse.Header.Get("Cache-Control") != "no-store" {
		t.Fatal("review image is missing or cacheable")
	}
	var clipDetails struct {
		YouTubeVideoID string `json:"youtube_video_id"`
	}
	moderator.json(http.MethodGet, fmt.Sprintf("%s/media/%d", path, video.ID), "", 200, &clipDetails)
	if clipDetails.YouTubeVideoID != "aR-KAldshAE" {
		t.Fatal("review video ID is missing")
	}

	var queue struct {
		Items []article `json:"items"`
	}
	moderator.json(http.MethodGet, articles, "", 200, &queue)
	if len(queue.Items) != 1 || queue.Items[0].ID != draft.ID {
		t.Fatalf("unexpected moderation queue: %+v", queue)
	}
	firstReview := queue.Items[0].Revision
	moderator.json(http.MethodPost, path+"/return", fmt.Sprintf(`{"revision":%d,"note":"Add description"}`, firstReview), 204, nil)
	moderator.json(http.MethodGet, privateImage, "", 404, nil)
	editor.json(http.MethodGet, path, "", 200, &draft)
	if draft.ReviewNote != "Add description" {
		t.Fatalf("review note missing in returned draft: %+v", draft)
	}
	updated := fmt.Sprintf(`{"revision":%d,"body":"Updated description",%s`, draft.Revision, draftBody[1:])
	editor.json(http.MethodPut, path, updated, 200, &draft)
	editor.json(http.MethodPost, path+"/submit", revisionBody(draft.Revision), 204, nil)
	moderator.json(http.MethodPost, path+"/publish", revisionBody(firstReview), 409, nil)
	moderator.json(http.MethodGet, path, "", 200, &draft)
	moderator.json(http.MethodPost, path+"/publish", revisionBody(draft.Revision), 204, nil)

	var published struct {
		Body string `json:"body"`
	}
	anonymous.json(http.MethodGet, publicURL, "", 200, &published)
	if published.Body != "Updated description" {
		t.Fatalf("published article body = %q", published.Body)
	}
	response, _ := anonymous.do(http.MethodGet, imageURL, "", nil, "", 200)
	if response.Header.Get("Content-Type") != "image/png" {
		t.Fatalf("public image type = %q", response.Header.Get("Content-Type"))
	}
	editor.json(http.MethodPost, "/api/auth/logout", "", 204, nil)
	editor.json(http.MethodGet, "/api/auth/session", "", 401, nil)
}

func revisionBody(revision int64) string {
	return fmt.Sprintf(`{"revision":%d}`, revision)
}

type sessionClient struct {
	t      *testing.T
	base   string
	client *http.Client
}

func newSessionClient(t *testing.T, base string) sessionClient {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	return sessionClient{t: t, base: base, client: &http.Client{Jar: jar}}
}

func (c sessionClient) json(method, path, body string, status int, out any) *http.Response {
	c.t.Helper()
	response, data := c.do(method, path, "application/json", strings.NewReader(body), "", status)
	if out != nil {
		decodeResponse(c.t, data, out)
	}
	return response
}

func (c sessionClient) do(method, path, contentType string, body io.Reader, origin string, status int) (*http.Response, []byte) {
	c.t.Helper()
	request, err := http.NewRequestWithContext(c.t.Context(), method, c.base+path, body)
	if err != nil {
		c.t.Fatal(err)
	}
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	if origin != "" {
		request.Header.Set("Origin", origin)
	}
	response, err := c.client.Do(request)
	if err != nil {
		c.t.Fatal(err)
	}
	defer response.Body.Close()
	data, err := io.ReadAll(response.Body)
	if err != nil {
		c.t.Fatal(err)
	}
	if response.StatusCode != status {
		c.t.Fatalf("%s %s returned %d, want %d: %s", method, path, response.StatusCode, status, data)
	}
	return response, data
}

func decodeResponse(t *testing.T, data []byte, out any) {
	t.Helper()
	if err := json.Unmarshal(data, out); err != nil {
		t.Fatal(err)
	}
}
