package postgres_test

import (
	"errors"
	"reflect"
	"testing"

	"runeterra-wiki/internal/domain"
	"runeterra-wiki/internal/postgres"
	"runeterra-wiki/internal/usecase"
)

func TestCharacterProfileWorkflow(t *testing.T) {
	pool := integrationPool(t)
	applySQL(t, pool, "migrations", "0001_init.sql")
	applySQL(t, pool, "demo.sql")
	for range 2 {
		applySQL(t, pool, "migrations", "0004_character_profile.sql")
		applySQL(t, pool, "migrations", "0005_character_profile_cleanup.sql")
		applySQL(t, pool, "migrations", "0006_wiki_article_details.sql")
		applySQL(t, pool, "character_demo.sql")
	}
	ctx := t.Context()
	store := postgres.New(pool)
	public := usecase.NewPublic(store)
	editorial := usecase.NewEditorial(store)
	lux, err := public.Article(ctx, "lux")
	if err != nil || lux.Profile == nil || len(lux.Profile.Resources) != 3 ||
		lux.Profile.FullName != "Люкс Краунгард" || len(lux.Profile.Nicknames) != 1 || len(lux.Profile.Connections) != 4 {
		t.Fatalf("seeded profile = %#v, error = %v", lux.Profile, err)
	}

	profile := &domain.CharacterProfile{
		FullName:    "Test champion",
		Abilities:   []domain.CharacterAbility{{Name: "Light", Description: "Shapes light."}},
		Resources:   []domain.CharacterResource{{Kind: domain.ResourceStory, Title: "Story", URL: "https://example.com/story"}},
		Regions:     []domain.CharacterRegion{{ProfileReference: domain.ProfileReference{Name: "Demacia", Slug: "demacia"}}},
		Nicknames:   []domain.CharacterNickname{{Name: "Light", Giver: &domain.ProfileReference{Name: "Sylas", Slug: "sylas"}}},
		Connections: []domain.CharacterConnection{{ProfileReference: domain.ProfileReference{Name: "Garen", Slug: "garen"}, Label: "Brother"}},
		Biography: []domain.BiographyStage{
			{Title: "Early life", Body: "Learns to control light."},
			{Title: "Sylas escapes", Body: "Witnesses the escape.", EventSlug: "sylas-escape"},
		},
	}
	input := usecase.DraftInput{Kind: domain.KindCharacter, Slug: "test-profile", Title: "Test", Body: "Biography", Profile: profile}
	invalid := input
	invalid.Kind = domain.KindEvent
	if _, err := editorial.CreateDraft(ctx, usecase.RoleEditor, invalid); !errors.Is(err, usecase.ErrInvalidInput) {
		t.Fatalf("unexpected error for profile on event: %v", err)
	}
	invalid = input
	invalid.Profile = &domain.CharacterProfile{Resources: []domain.CharacterResource{
		{Kind: domain.ResourceStory, Title: "Invalid URL", URL: "javascript:alert(1)"},
	}}
	if _, err := editorial.CreateDraft(ctx, usecase.RoleEditor, invalid); !errors.Is(err, usecase.ErrInvalidInput) {
		t.Fatalf("unexpected error for invalid resource URL: %v", err)
	}
	invalid.Profile = &domain.CharacterProfile{Biography: []domain.BiographyStage{
		{Title: "Early life", Body: "Learns to control light.", EventSlug: "lux"},
	}}
	if _, err := editorial.CreateDraft(ctx, usecase.RoleEditor, invalid); !errors.Is(err, usecase.ErrBiographyEvent) {
		t.Fatalf("unexpected error for a link to a non-event article: %v", err)
	}

	created, err := editorial.CreateDraft(ctx, usecase.RoleEditor, input)
	if err != nil {
		t.Fatal(err)
	}
	input.Profile = nil
	updated, err := editorial.EditDraft(ctx, usecase.RoleEditor, created.Article.ID, created.Revision, input)
	if err != nil || !reflect.DeepEqual(updated.Profile, profile) {
		t.Fatalf("editing without profile returned %#v, error = %v", updated.Profile, err)
	}
	if _, err := public.Article(ctx, input.Slug); !errors.Is(err, usecase.ErrNotFound) {
		t.Fatalf("draft visible in public API: %v", err)
	}
	if err := editorial.Submit(ctx, usecase.RoleEditor, created.Article.ID, updated.Revision); err != nil {
		t.Fatal(err)
	}
	review, err := editorial.Article(ctx, usecase.RoleModerator, created.Article.ID)
	if err != nil || !reflect.DeepEqual(review.Profile, profile) {
		t.Fatalf("moderation profile = %#v, error = %v", review.Profile, err)
	}
	if err := editorial.Publish(ctx, usecase.RoleModerator, created.Article.ID, review.Revision); err != nil {
		t.Fatal(err)
	}
	published, err := public.Article(ctx, input.Slug)
	if err != nil || !reflect.DeepEqual(published.Profile, profile) {
		t.Fatalf("published profile = %#v, error = %v", published.Profile, err)
	}
}

func TestCharacterProfileCleanup(t *testing.T) {
	pool := integrationPool(t)
	applySQL(t, pool, "migrations", "0001_init.sql")
	applySQL(t, pool, "migrations", "0004_character_profile.sql")
	ctx := t.Context()
	if _, err := pool.Exec(ctx, `
		INSERT INTO articles (kind, slug, title, status, character_profile) VALUES
		  ('character', 'old-profile', 'Old profile', 'published', '{
		    "occupation": "Защитник", "status": "Жив",
		    "birth_region": {"name": "Демасия", "slug": "demacia"},
		    "family": "Дюран - создатель. Гарен, брат. ДЮРАН, дубль.",
		    "connections": [{"name": "Гарен", "slug": "garen", "label": "Старший брат"}],
		    "equipment": "Старое значение"
		  }'),
		  ('character', 'empty-status', 'Empty status', 'draft', '{"statuses":[],"status":"Старый статус","equipment":"Старое значение"}')`); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		applySQL(t, pool, "migrations", "0005_character_profile_cleanup.sql")
	}
	applySQL(t, pool, "migrations", "0006_wiki_article_details.sql")
	store := postgres.New(pool)
	page, err := usecase.NewPublic(store).Article(ctx, "old-profile")
	if err != nil {
		t.Fatal(err)
	}
	profile := page.Profile
	if profile == nil || !reflect.DeepEqual(profile.Statuses, []string{"Жив"}) ||
		!reflect.DeepEqual(profile.Occupations, []string{"Защитник"}) ||
		len(profile.Regions) != 1 || profile.Regions[0].Label != "Регион рождения" ||
		len(profile.Connections) != 2 || profile.Connections[0].Slug != "garen" ||
		profile.Connections[1].Name != "Дюран" || profile.Connections[1].Label != "создатель" {
		t.Fatalf("migrated profile = %#v", profile)
	}
	var draftID domain.ArticleID
	var revision int64
	var statuses string
	if err := pool.QueryRow(ctx, "SELECT id, revision, character_profile->>'statuses' FROM articles WHERE slug = 'empty-status'").
		Scan(&draftID, &revision, &statuses); err != nil || revision != 2 || statuses != "[]" {
		t.Fatalf("migrated draft revision = %d, statuses = %q, error = %v", revision, statuses, err)
	}
	editorial := usecase.NewEditorial(store)
	if _, err := editorial.EditDraft(ctx, usecase.RoleEditor, draftID, revision, usecase.DraftInput{
		Kind: domain.KindCharacter, Slug: "empty-status", Title: "Empty status",
		Profile: &domain.CharacterProfile{Age: "21 год"},
	}); err != nil {
		t.Fatal(err)
	}
	var archived, age string
	if err := pool.QueryRow(ctx, "SELECT character_profile->'_legacy'->>'equipment', character_profile->>'age' FROM articles WHERE id = $1", draftID).
		Scan(&archived, &age); err != nil || archived != "Старое значение" || age != "21 год" {
		t.Fatalf("archived value = %q, age = %q, error = %v", archived, age, err)
	}
}
