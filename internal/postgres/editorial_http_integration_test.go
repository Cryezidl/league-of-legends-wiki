package postgres_test

import (
	"bytes"
	"encoding/binary"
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
	applySQL(t, pool, "character_demo.sql")
	applySQL(t, pool, "migrations", "0006_wiki_article_details.sql")
	applySQL(t, pool, "migrations", "0007_model_media.sql")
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
	var region, video, illustration, model resourceID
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

	const modelUpload = "/api/editorial/media/models"
	metadata := `{"asset":{"version":"2.0"},"meshes":[{"primitives":[{"attributes":{"POSITION":0}}]}],"accessors":[{"componentType":5126,"count":3,"type":"VEC3","min":[0,0,0],"max":[0,0,0]}]}`
	metadata += strings.Repeat(" ", (4-len(metadata)%4)%4)
	glb := make([]byte, 20+len(metadata))
	copy(glb, "glTF")
	binary.LittleEndian.PutUint32(glb[4:], 2)
	binary.LittleEndian.PutUint32(glb[8:], uint32(len(glb)))
	binary.LittleEndian.PutUint32(glb[12:], uint32(len(metadata)))
	copy(glb[16:], "JSON")
	copy(glb[20:], metadata)
	uploadModel := func(client sessionClient, data []byte, status int) []byte {
		var body bytes.Buffer
		form := multipart.NewWriter(&body)
		part, err := form.CreateFormFile("file", "model.glb")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write(data); err != nil {
			t.Fatal(err)
		}
		if err := form.Close(); err != nil {
			t.Fatal(err)
		}
		_, payload := client.do(http.MethodPost, modelUpload, form.FormDataContentType(), &body, "", status)
		return payload
	}
	uploadModel(moderator, glb, 403)
	uploadModel(editor, glb[:len(glb)-1], 400)
	decodeResponse(t, uploadModel(editor, glb, 201), &model)

	draftBody := fmt.Sprintf(`{"kind":"location","slug":"editorial-http-location","title":"New location","region_id":%d,
		"marker":{"x":0.5,"y":0.5},"media":[{"media_id":%d},{"media_id":%d,"position":1},{"media_id":%d,"position":2}]}`, region.ID, illustration.ID, video.ID, model.ID)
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
	modelURL := fmt.Sprintf("/api/media/%d", model.ID)
	privateModel := fmt.Sprintf("%s/media/%d/file", path, model.ID)
	anonymous.json(http.MethodGet, modelURL, "", 404, nil)
	anonymous.json(http.MethodGet, privateModel, "", 401, nil)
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
	modelResponse, reviewModel := moderator.do(http.MethodGet, privateModel, "", nil, "", 200)
	if !bytes.Equal(glb, reviewModel) || modelResponse.Header.Get("Content-Type") != "model/gltf-binary" {
		t.Fatal("review did not return the GLB model")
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
		Body  string `json:"body"`
		Media []struct {
			Kind     string `json:"kind"`
			ModelURL string `json:"model_url"`
		} `json:"media"`
	}
	anonymous.json(http.MethodGet, publicURL, "", 200, &published)
	if len(published.Media) != 3 || published.Media[2].Kind != "model" || published.Media[2].ModelURL != modelURL {
		t.Fatalf("public article is missing the model: %+v", published.Media)
	}
	modelResponse, publicModel := anonymous.do(http.MethodGet, modelURL, "", nil, "", 200)
	if !bytes.Equal(glb, publicModel) || modelResponse.Header.Get("Content-Type") != "model/gltf-binary" {
		t.Fatal("public API did not return the GLB model")
	}
	if published.Body != "Updated description" {
		t.Fatalf("published article body = %q", published.Body)
	}
	response, _ := anonymous.do(http.MethodGet, imageURL, "", nil, "", 200)
	if response.Header.Get("Content-Type") != "image/png" {
		t.Fatalf("public image type = %q", response.Header.Get("Content-Type"))
	}

	const editURL = "/api/editorial/published/editorial-http-location"
	editor.json(http.MethodGet, "/api/editorial/published/demo-unpublished-event", "", 404, nil)
	anonymous.json(http.MethodGet, editURL, "", 401, nil)
	moderator.json(http.MethodGet, editURL, "", 403, nil)
	var editing article
	editor.json(http.MethodGet, editURL, "", 200, &editing)
	editor.json(http.MethodGet, privateImage, "", 200, nil)
	patch := fmt.Sprintf(`{"revision":%d,"field":"body","value":"Public edit"}`, editing.Revision)
	anonymous.json(http.MethodPatch, editURL, patch, 401, nil)
	moderator.json(http.MethodPatch, editURL, patch, 403, nil)
	editor.do(http.MethodPatch, editURL, "application/json", strings.NewReader(patch), "https://other.example", 403)
	var saved article
	editor.json(http.MethodPatch, editURL, patch, 200, &saved)
	if saved.Status != "published" || saved.ID != editing.ID || saved.Revision != editing.Revision+1 {
		t.Fatalf("invalid published edit: %+v", saved)
	}
	editor.json(http.MethodPatch, editURL, patch, 409, nil)
	editor.json(http.MethodPatch, editURL, fmt.Sprintf(`{"revision":%d,"field":"slug","value":"new-address"}`, saved.Revision), 400, nil)
	anonymous.json(http.MethodGet, publicURL, "", 200, &published)
	if published.Body != "Public edit" {
		t.Fatalf("public edit was not persisted: %+v", published)
	}
	anonymous.json(http.MethodGet, imageURL, "", 200, nil)

	const luxEditURL = "/api/editorial/published/lux"
	editor.json(http.MethodGet, luxEditURL, "", 200, &editing)
	editor.json(http.MethodPatch, luxEditURL, fmt.Sprintf(
		`{"revision":%d,"field":"profile.age","value":"22 года"}`, editing.Revision), 200, &saved)
	editor.json(http.MethodPatch, luxEditURL, fmt.Sprintf(
		`{"revision":%d,"field":"profile.unknown","value":"invalid"}`, saved.Revision), 400, nil)
	var lux struct {
		Profile struct {
			Age       string          `json:"age"`
			Nicknames json.RawMessage `json:"nicknames"`
		} `json:"profile"`
		Related []json.RawMessage `json:"related"`
	}
	anonymous.json(http.MethodGet, "/api/articles/lux", "", 200, &lux)
	if lux.Profile.Age != "22 года" || len(lux.Profile.Nicknames) == 0 || len(lux.Related) == 0 {
		t.Fatalf("profile patch erased other content: %+v", lux)
	}
	stages := `[{"title":"Early years","body":"A stage without an event."},
		{"title":"Escape","body":"A separate biographical account.","event_slug":"sylas-escape"}]`
	editor.json(http.MethodPatch, luxEditURL, fmt.Sprintf(
		`{"revision":%d,"field":"profile.biography","value":[{"title":"Wrong link","body":"Test","event_slug":"demacia"}]}`, saved.Revision), 400, nil)
	editor.json(http.MethodPatch, luxEditURL, fmt.Sprintf(
		`{"revision":%d,"field":"profile.biography","value":%s}`, saved.Revision, stages), 200, &saved)
	var biography struct {
		Profile struct {
			Biography []struct {
				Title     string `json:"title"`
				Body      string `json:"body"`
				EventSlug string `json:"event_slug"`
			} `json:"biography"`
		} `json:"profile"`
	}
	anonymous.json(http.MethodGet, "/api/articles/lux", "", 200, &biography)
	list := biography.Profile.Biography
	if len(list) != 2 || list[0].Title != "Early years" || list[0].EventSlug != "" ||
		list[1].Body != "A separate biographical account." || list[1].EventSlug != "sylas-escape" {
		t.Fatalf("biography stages = %+v", list)
	}
	editor.json(http.MethodPatch, luxEditURL, fmt.Sprintf(
		`{"revision":%d,"field":"profile.biography","value":[]}`, saved.Revision), 200, &saved)
	applySQL(t, pool, "character_demo.sql")
	anonymous.json(http.MethodGet, "/api/articles/lux", "", 200, &biography)
	if len(biography.Profile.Biography) != 0 {
		t.Fatal("demo setup restored biography stages after removal")
	}
	moderator.json(http.MethodGet, articles, "", 200, &queue)
	if len(queue.Items) != 0 {
		t.Fatalf("published edit entered moderation: %+v", queue.Items)
	}

	var sample resourceID
	editor.json(http.MethodGet, "/api/editorial/references/demo-unpublished-event", "", 200, &sample)
	samplePath := fmt.Sprintf("%s/%d", articles, sample.ID)
	editor.json(http.MethodGet, samplePath, "", 200, &draft)
	characterBody := fmt.Sprintf(`{"revision":%d,"kind":"character","slug":"demo-character",
		"title":"New character","body":"Biography","profile":{"full_name":"New character"}}`, draft.Revision)
	editor.json(http.MethodPut, samplePath, characterBody, 200, &saved)
	if saved.ID != sample.ID || saved.Status != "draft" {
		t.Fatalf("type change did not keep the draft: %+v", saved)
	}
	editor.json(http.MethodPost, samplePath+"/submit", revisionBody(saved.Revision), 204, nil)

	var linkedRegion article
	editor.json(http.MethodPost, articles, `{"kind":"region","slug":"draft-region","title":"Draft region"}`, 201, &linkedRegion)
	editor.json(http.MethodPost, articles, fmt.Sprintf(`{"kind":"location","slug":"draft-place","title":"Place","region_id":%d}`, linkedRegion.ID), 201, nil)
	editor.json(http.MethodPut, fmt.Sprintf("%s/%d", articles, linkedRegion.ID), fmt.Sprintf(
		`{"revision":%d,"kind":"character","slug":"draft-region","title":"Draft region"}`, linkedRegion.Revision), 409, nil)

	publish := func(draft article) {
		t.Helper()
		path := fmt.Sprintf("%s/%d", articles, draft.ID)
		editor.json(http.MethodPost, path+"/submit", revisionBody(draft.Revision), 204, nil)
		moderator.json(http.MethodPost, path+"/publish", revisionBody(draft.Revision+1), 204, nil)
	}

	var luxRef, sylasRef, freljord, capital resourceID
	editor.json(http.MethodGet, "/api/editorial/references/lux", "", 200, &luxRef)
	editor.json(http.MethodGet, "/api/editorial/references/sylas", "", 200, &sylasRef)
	editor.json(http.MethodGet, "/api/editorial/references/freljord", "", 200, &freljord)
	editor.json(http.MethodGet, "/api/editorial/references/great-city-of-demacia", "", 200, &capital)
	const regionURL = "/api/articles/demacia"
	var regionPage struct {
		Body    string `json:"body"`
		Details struct {
			SymbolURL       string `json:"symbol_url"`
			Summary         string `json:"summary"`
			History         string `json:"history"`
			Geography       string `json:"geography"`
			Culture         string `json:"culture"`
			Representatives []struct {
				Slug     string `json:"slug"`
				ImageURL string `json:"image_url"`
			} `json:"representatives"`
			Related []struct {
				Slug string `json:"slug"`
			} `json:"related_characters"`
			Connections []struct {
				Slug string `json:"slug"`
			} `json:"connections"`
			RepresentativeNames []string `json:"representative_names"`
			ConnectionNames     []string `json:"connection_names"`
		} `json:"region_details"`
	}
	anonymous.json(http.MethodGet, regionURL, "", 200, &regionPage)
	if regionPage.Body == "" || regionPage.Details.Summary != regionPage.Body {
		t.Fatalf("legacy region summary = %+v", regionPage)
	}
	patchField := func(path string, revision int64, field, value string, status int, out any) {
		t.Helper()
		editor.json(http.MethodPatch, path, fmt.Sprintf(`{"revision":%d,"field":%q,"value":%s}`, revision, field, value), status, out)
	}
	editor.json(http.MethodGet, luxEditURL, "", 200, &editing)
	patchField(luxEditURL, editing.Revision, "media", fmt.Sprintf(`[{"media_id":%d}]`, illustration.ID), 200, nil)
	const regionEditURL = "/api/editorial/published/demacia"
	editor.json(http.MethodGet, regionEditURL, "", 200, &editing)
	patchField(regionEditURL, editing.Revision, "region_details", fmt.Sprintf(`{"symbol_id":%d}`, video.ID), 400, nil)
	patchField(regionEditURL, editing.Revision, "region_details", fmt.Sprintf(
		`{"symbol_id":%d,"summary":"Summary","history":"History","geography":"Geography","culture":"Culture"}`, illustration.ID), 200, &saved)
	patchField(regionEditURL, saved.Revision, "links", fmt.Sprintf(`[
		{"target_id":%d,"kind":"region_representative"},
		{"target_id":%d,"kind":"region_related_character"}]`, luxRef.ID, sylasRef.ID), 200, nil)
	anonymous.json(http.MethodGet, regionURL, "", 200, &regionPage)
	details := regionPage.Details
	if details.SymbolURL != imageURL || details.Summary != "Summary" || details.History != "History" ||
		details.Geography != "Geography" || details.Culture != "Culture" ||
		len(details.Representatives) != 1 || details.Representatives[0].Slug != "lux" ||
		details.Representatives[0].ImageURL != imageURL || len(details.Related) != 1 || details.Related[0].Slug != "sylas" {
		t.Fatalf("public region details = %+v", details)
	}

	editor.json(http.MethodPost, articles, fmt.Sprintf(`{"kind":"event","slug":"test-event-details","title":"Event",
		"body":"Event description","event_references":[
		{"kind":"event_region","name":"Первые земли"},{"kind":"event_location","name":"Мистфолл"},
		{"kind":"event_participation","name":"Титаны","description":"Спустились с небес"}],
		"links":[{"target_id":%d,"kind":"event_location"},
		{"target_id":%d,"kind":"event_region"},{"target_id":%d,"kind":"event_region"},
		{"target_id":%d,"kind":"event_region"},{"target_id":%d,"kind":"event_participation","label":"Opened the gate"},
		{"target_id":%d,"kind":"event_participation"}],"media":[{"media_id":%d}]}`,
		capital.ID, region.ID, freljord.ID, linkedRegion.ID, luxRef.ID, sample.ID, video.ID), 201, &draft)
	publish(draft)
	var eventPage struct {
		Body    string            `json:"body"`
		Media   []json.RawMessage `json:"media"`
		Details struct {
			Regions []struct {
				Slug string `json:"slug"`
			} `json:"regions"`
			Participants []struct {
				Character struct {
					Slug string `json:"slug"`
				} `json:"character"`
				Description string `json:"description"`
			} `json:"participants"`
			Locations []struct {
				Slug string `json:"slug"`
			} `json:"locations"`
			References []struct {
				Name        string `json:"name"`
				Description string `json:"description"`
			} `json:"references"`
		} `json:"event_details"`
	}
	anonymous.json(http.MethodGet, "/api/articles/test-event-details", "", 200, &eventPage)
	regions, participants := eventPage.Details.Regions, eventPage.Details.Participants
	if eventPage.Body != "Event description" || len(eventPage.Media) != 1 ||
		len(regions) != 2 || regions[0].Slug != "demacia" || regions[1].Slug != "freljord" ||
		len(participants) != 1 || participants[0].Character.Slug != "lux" || participants[0].Description != "Opened the gate" {
		t.Fatalf("public event = %+v", eventPage)
	}
	if len(eventPage.Details.Locations) != 1 || eventPage.Details.Locations[0].Slug != "great-city-of-demacia" ||
		len(eventPage.Details.References) != 3 || eventPage.Details.References[0].Name != "Первые земли" ||
		eventPage.Details.References[1].Name != "Мистфолл" || eventPage.Details.References[2].Description != "Спустились с небес" {
		t.Fatalf("public event references = %+v", eventPage.Details)
	}
	const eventEditURL = "/api/editorial/published/test-event-details"
	editor.json(http.MethodGet, eventEditURL, "", 200, &editing)
	patchField(eventEditURL, editing.Revision, "event", `{"time_label":"Древность","order":-9000}`, 200, &saved)
	patchField(eventEditURL, saved.Revision, "event_links", fmt.Sprintf(`{"links":[
		{"target_id":%d,"kind":"event_location","label":"Мистфолл"},{"target_id":%d,"kind":"event_region"},
		{"target_id":%d,"kind":"event_participation","label":"Opened the gate"}],"event_references":[
		{"kind":"event_region","name":"Первые земли"},{"kind":"event_participation","name":"Титаны","description":"Спустились с небес"}]}`,
		capital.ID, freljord.ID, luxRef.ID), 200, &saved)
	anonymous.json(http.MethodGet, "/api/articles/test-event-details", "", 200, &eventPage)
	if len(eventPage.Details.Locations) != 1 || len(eventPage.Details.References) != 2 || len(eventPage.Media) != 1 ||
		eventPage.Details.References[1].Description != "Спустились с небес" {
		t.Fatalf("attaching an event reference changed unrelated content: %+v", eventPage)
	}
	var timeline struct {
		Items []struct {
			Article struct {
				Slug string `json:"slug"`
			} `json:"article"`
		} `json:"items"`
	}
	anonymous.json(http.MethodGet, "/api/timeline?region=freljord", "", 200, &timeline)
	if len(timeline.Items) != 1 || timeline.Items[0].Article.Slug != "test-event-details" {
		t.Fatalf("timeline for direct region = %+v", timeline.Items)
	}

	editor.json(http.MethodPost, articles, fmt.Sprintf(`{"kind":"item","slug":"test-item-details","title":"Item",
		"body":"Item history","item_details":{"type":"Artifact","origin":"Demacia"},
		"media":[{"media_id":%d,"position":0},{"media_id":%d,"position":1}]}`, video.ID, illustration.ID), 201, &draft)
	publish(draft)
	var itemPage struct {
		Body    string `json:"body"`
		Details struct {
			Type   string `json:"type"`
			Origin string `json:"origin"`
		} `json:"item_details"`
	}
	anonymous.json(http.MethodGet, "/api/articles/test-item-details", "", 200, &itemPage)
	if itemPage.Body != "Item history" || itemPage.Details.Type != "Artifact" || itemPage.Details.Origin != "Demacia" {
		t.Fatalf("public item = %+v", itemPage)
	}
	var catalog struct {
		Items []struct {
			Slug     string `json:"slug"`
			ImageURL string `json:"image_url"`
		} `json:"items"`
	}
	anonymous.json(http.MethodGet, "/api/articles?type=item", "", 200, &catalog)
	if len(catalog.Items) != 1 || catalog.Items[0].Slug != "test-item-details" || catalog.Items[0].ImageURL != imageURL {
		t.Fatalf("item catalog = %+v", catalog.Items)
	}

	editor.json(http.MethodGet, regionEditURL, "", 200, &editing)
	links := fmt.Sprintf(`[{"target_id":%d,"kind":"region_representative"},
		{"target_id":%d,"kind":"region_related_character"},{"target_id":%d,"kind":"region_connection"}]`,
		luxRef.ID, sylasRef.ID, draft.ID)
	namedRegion := fmt.Sprintf(`{"links":%s,"representative_names":["Треш"],"connection_names":["Другой артефакт"]}`, links)
	patchField(regionEditURL, editing.Revision, "region_links", namedRegion, 200, &saved)
	regionPage.Details.RepresentativeNames = nil
	regionPage.Details.ConnectionNames = nil
	anonymous.json(http.MethodGet, regionURL, "", 200, &regionPage)
	if len(regionPage.Details.RepresentativeNames) != 1 || regionPage.Details.RepresentativeNames[0] != "Треш" ||
		len(regionPage.Details.ConnectionNames) != 1 || regionPage.Details.ConnectionNames[0] != "Другой артефакт" ||
		len(regionPage.Details.Connections) != 2 || regionPage.Details.Connections[1].Slug != "test-item-details" {
		t.Fatalf("region references with names and article = %+v", regionPage.Details)
	}

	var character article
	editor.json(http.MethodPost, articles, `{"kind":"character","slug":"test-thresh","title":"Треш"}`, 201, &character)
	publish(character)
	attached := fmt.Sprintf(`{"links":%s,{"target_id":%d,"kind":"region_representative","label":"Треш"}],
		"representative_names":[],"connection_names":["Другой артефакт"]}`, strings.TrimSuffix(links, "]"), character.ID)
	patchField(regionEditURL, saved.Revision, "region_links", attached, 200, &saved)
	applySQL(t, pool, "migrations", "0006_wiki_article_details.sql")
	regionPage.Details.RepresentativeNames = nil
	anonymous.json(http.MethodGet, regionURL, "", 200, &regionPage)
	if len(regionPage.Details.RepresentativeNames) != 0 || len(regionPage.Details.Representatives) != 2 ||
		regionPage.Details.Representatives[1].Slug != "test-thresh" || regionPage.Details.History != "History" ||
		len(regionPage.Details.ConnectionNames) != 1 || len(regionPage.Details.Connections) != 2 {
		t.Fatalf("attaching character changed unrelated region fields: %+v", regionPage.Details)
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
