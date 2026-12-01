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
		applySQL(t, pool, "character_demo.sql")
	}
	ctx := t.Context()
	store := postgres.New(pool)
	public := usecase.NewPublic(store)
	editorial := usecase.NewEditorial(store)
	lux, err := public.Article(ctx, "lux")
	if err != nil || lux.Profile == nil || len(lux.Profile.Resources) != 3 ||
		lux.Profile.FullName != "Люкс Краунгард" || len(lux.Profile.Nicknames) != 1 || len(lux.Profile.Connections) != 2 {
		t.Fatalf("seeded profile = %#v, error = %v", lux.Profile, err)
	}

	profile := &domain.CharacterProfile{
		FullName:    "Test champion",
		Abilities:   []domain.CharacterAbility{{Name: "Light", Description: "Shapes light."}},
		Resources:   []domain.CharacterResource{{Kind: domain.ResourceStory, Title: "Story", URL: "https://example.com/story"}},
		BirthRegion: &domain.ProfileReference{Name: "Demacia", Slug: "demacia"},
		Nicknames:   []domain.CharacterNickname{{Name: "Light", Giver: &domain.ProfileReference{Name: "Sylas", Slug: "sylas"}}},
		Connections: []domain.CharacterConnection{{ProfileReference: domain.ProfileReference{Name: "Garen", Slug: "garen"}, Label: "Brother"}},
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
