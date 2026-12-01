package postgres_test

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"os"
	"slices"
	"testing"

	"runeterra-wiki/internal/domain"
	"runeterra-wiki/internal/localmedia"
	"runeterra-wiki/internal/postgres"
	"runeterra-wiki/internal/usecase"
)

func TestEditorialPersistence(t *testing.T) {
	pool := integrationPool(t)
	applySQL(t, pool, "migrations", "0001_init.sql")
	applySQL(t, pool, "migrations", "0004_character_profile.sql")
	applySQL(t, pool, "migrations", "0006_wiki_article_details.sql")
	applySQL(t, pool, "demo.sql")
	ctx := t.Context()
	store := postgres.New(pool)
	editorial := usecase.NewEditorial(store)
	public := usecase.NewPublic(store)

	root := t.TempDir()
	images, err := localmedia.NewImages(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { images.Close() })
	var pngData bytes.Buffer
	if err := png.Encode(&pngData, image.NewGray(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	if _, err := editorial.UploadImage(ctx, usecase.RoleEditor, images, "Test", "bad-url", bytes.NewReader(pngData.Bytes())); !errors.Is(err, usecase.ErrInvalidInput) {
		t.Fatalf("image with invalid source: %v", err)
	}
	if entries, err := os.ReadDir(root); err != nil || len(entries) != 0 {
		t.Fatalf("rejected image left files behind: %v, %v", entries, err)
	}
	illustration, err := editorial.UploadImage(ctx, usecase.RoleEditor, images, "Иллюстрация", "", bytes.NewReader(pngData.Bytes()))
	if err != nil || illustration.ID <= 0 || illustration.StorageKey == "" {
		t.Fatalf("registered image = %+v, error = %v", illustration, err)
	}

	clip := domain.MediaAsset{Kind: domain.MediaYouTube, YouTubeVideoID: "aR-KAldshAE", Title: "Alternative title"}
	video, err := editorial.RegisterMedia(ctx, usecase.RoleEditor, clip)
	if err != nil {
		t.Fatal(err)
	}
	repeatedVideo, err := editorial.RegisterMedia(ctx, usecase.RoleEditor, clip)
	if err != nil || repeatedVideo != video || video.Title != "Warriors" {
		t.Fatalf("reusing video metadata: first=%+v, second=%+v, error=%v", video, repeatedVideo, err)
	}

	var regionID, characterID domain.ArticleID
	err = pool.QueryRow(ctx, `
		SELECT region.id, champion.id FROM articles region CROSS JOIN articles champion
		WHERE region.slug = 'demacia' AND champion.slug = 'lux'`).Scan(&regionID, &characterID)
	if err != nil {
		t.Fatal(err)
	}
	locationInput := usecase.DraftInput{
		Kind: domain.KindLocation, Slug: "reviewed-location", Title: "Тестовая локация",
		RegionID: &characterID,
		Marker:   &usecase.MarkerPosition{X: 0.3, Y: 0.5},
		Media:    []usecase.DraftMedia{{MediaID: illustration.ID, Caption: "Карта места"}},
	}
	if _, err := editorial.CreateDraft(ctx, usecase.RoleEditor, locationInput); !errors.Is(err, usecase.ErrInvalidInput) {
		t.Fatalf("character used as a containing region: %v", err)
	}
	locationInput.RegionID = &regionID
	location, err := editorial.CreateDraft(ctx, usecase.RoleEditor, locationInput)
	if err != nil || location.Revision != 1 {
		t.Fatalf("new location = %+v, error = %v", location, err)
	}
	id := location.Article.ID

	order := 30
	event, err := editorial.CreateDraft(ctx, usecase.RoleEditor, usecase.DraftInput{
		Kind: domain.KindEvent, Slug: "reviewed-event", Title: "Событие в локации",
		Links: []usecase.DraftLink{
			{TargetID: id, Kind: domain.RelationEventLocation},
			{TargetID: characterID, Kind: domain.RelationEventParticipation},
		},
		Event: &usecase.EventTiming{TimeLabel: "После побега", Order: &order},
		Media: []usecase.DraftMedia{{MediaID: video.ID}},
	})
	if err != nil {
		t.Fatal(err)
	}
	invalidEdit := locationInput
	invalidEdit.Title = "This change must roll back"
	invalidEdit.Media = []usecase.DraftMedia{{MediaID: illustration.ID + 10000}}
	if _, err := editorial.EditDraft(ctx, usecase.RoleEditor, id, location.Revision, invalidEdit); !errors.Is(err, usecase.ErrInvalidInput) {
		t.Fatalf("saving with missing media: %v", err)
	}
	stored, err := editorial.Article(ctx, usecase.RoleEditor, id)
	if err != nil || stored.Revision != location.Revision || stored.Article.Title != locationInput.Title ||
		!slices.Equal(stored.Media, locationInput.Media) || stored.Marker == nil || *stored.Marker != *locationInput.Marker {
		t.Fatalf("failed edit changed the stored draft: %+v, error = %v", stored, err)
	}
	submit := func(item usecase.ManagedArticle) {
		t.Helper()
		if err := editorial.Submit(ctx, usecase.RoleEditor, item.Article.ID, item.Revision); err != nil {
			t.Fatal(err)
		}
	}
	submit(location)
	queue, err := editorial.Queue(ctx, usecase.RoleModerator, usecase.Page{})
	if err != nil || len(queue) != 1 || queue[0].ID != id {
		t.Fatalf("moderation queue = %+v, error = %v", queue, err)
	}
	firstReview := queue[0].Revision
	if err := editorial.Return(ctx, usecase.RoleModerator, id, firstReview, "Уточнить описание"); err != nil {
		t.Fatal(err)
	}
	returned, err := editorial.Article(ctx, usecase.RoleEditor, id)
	if err != nil {
		t.Fatal(err)
	}
	locationInput.Body = "Исправленное описание"
	edited, err := editorial.EditDraft(ctx, usecase.RoleEditor, id, returned.Revision, locationInput)
	if err != nil || edited.Article.ReviewNote != "Уточнить описание" {
		t.Fatalf("edited draft = %+v, error = %v", edited, err)
	}
	submit(edited)
	if err := store.UpdateReview(ctx, id, firstReview, domain.StatusPublished, ""); !errors.Is(err, usecase.ErrConflict) {
		t.Fatalf("database accepted a stale decision: %v", err)
	}
	publish := func(articleID domain.ArticleID) {
		t.Helper()
		review, err := editorial.Article(ctx, usecase.RoleModerator, articleID)
		if err != nil {
			t.Fatal(err)
		}
		if err := editorial.Publish(ctx, usecase.RoleModerator, articleID, review.Revision); err != nil {
			t.Fatal(err)
		}
	}
	publish(id)
	submit(event)
	publish(event.Article.ID)

	page, err := public.Article(ctx, locationInput.Slug)
	if err != nil || page.Body != locationInput.Body || len(page.Media) != 1 || page.Media[0].Asset != illustration {
		t.Fatalf("published location = %+v, error = %v", page, err)
	}
	if !slices.ContainsFunc(page.Related, func(link usecase.RelatedArticle) bool {
		return link.Article.Slug == event.Article.Slug && link.Kind == domain.RelationEventLocation && link.Incoming
	}) {
		t.Fatalf("editing the location lost a link owned by the event: %+v", page.Related)
	}
	timeline, err := public.Timeline(ctx, usecase.TimelineFilter{RegionSlug: "demacia", CharacterSlug: "lux"})
	if err != nil || !slices.ContainsFunc(timeline, func(entry usecase.TimelineEntry) bool {
		return entry.Article.Slug == event.Article.Slug && entry.Order != nil && *entry.Order == order &&
			entry.TimeLabel == "После побега"
	}) {
		t.Fatalf("published event missing from the filtered timeline: %+v, error = %v", timeline, err)
	}
}
