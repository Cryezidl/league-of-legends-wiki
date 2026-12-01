package usecase

import (
	"context"
	"errors"
	"testing"

	"runeterra-wiki/internal/domain"
)

func TestEditorialWorkflow(t *testing.T) {
	ctx := t.Context()
	store := &editorialMemory{}
	service := NewEditorial(store)
	input := DraftInput{Kind: domain.KindLocation, Slug: "test-location", Title: "Test location"}

	if _, err := service.CreateDraft(ctx, RoleModerator, input); !errors.Is(err, ErrForbidden) {
		t.Fatalf("moderator creating a draft: %v", err)
	}
	draft, err := service.CreateDraft(ctx, RoleEditor, input)
	if err != nil {
		t.Fatal(err)
	}
	id := draft.Article.ID
	if _, err := service.Article(ctx, RoleModerator, id); !errors.Is(err, ErrNotFound) {
		t.Fatalf("moderator opening a draft: %v", err)
	}
	if err := service.Publish(ctx, RoleEditor, id, draft.Revision); !errors.Is(err, ErrForbidden) {
		t.Fatalf("editor publishing: %v", err)
	}
	if err := service.Submit(ctx, RoleEditor, id, draft.Revision); err != nil {
		t.Fatal(err)
	}

	firstReview, err := service.Article(ctx, RoleModerator, id)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.EditDraft(ctx, RoleEditor, id, firstReview.Revision, input); !errors.Is(err, domain.ErrInvalidTransition) {
		t.Fatalf("editing during review: %v", err)
	}
	const note = "Уточнить источник"
	if err := service.Return(ctx, RoleModerator, id, firstReview.Revision, note); err != nil {
		t.Fatal(err)
	}
	returned, err := service.Article(ctx, RoleEditor, id)
	if err != nil {
		t.Fatal(err)
	}
	input.Body = "Исправленный текст"
	edited, err := service.EditDraft(ctx, RoleEditor, id, returned.Revision, input)
	if err != nil {
		t.Fatal(err)
	}
	if edited.Article.Body != input.Body || edited.Article.ReviewNote != note {
		t.Fatalf("edited article: %+v", edited.Article)
	}
	if err := service.Submit(ctx, RoleEditor, id, edited.Revision); err != nil {
		t.Fatal(err)
	}
	if err := service.Publish(ctx, RoleModerator, id, firstReview.Revision); !errors.Is(err, ErrConflict) {
		t.Fatalf("publishing stale revision: %v", err)
	}
	current, err := service.Article(ctx, RoleModerator, id)
	if err != nil {
		t.Fatal(err)
	}
	if err := service.Publish(ctx, RoleModerator, id, current.Revision); err != nil {
		t.Fatal(err)
	}
	if store.item.Article.Status != domain.StatusPublished || store.item.Article.ReviewNote != "" {
		t.Fatalf("published article: %+v", store.item.Article)
	}
}

type editorialMemory struct {
	EditorialStore
	item ManagedArticle
}

func (m *editorialMemory) Find(_ context.Context, id domain.ArticleID) (ManagedArticle, error) {
	if id != m.item.Article.ID {
		return ManagedArticle{}, ErrNotFound
	}
	return m.item, nil
}

func (m *editorialMemory) InsertDraft(_ context.Context, draft ManagedArticle) (ManagedArticle, error) {
	draft.Article.ID = 1
	draft.Revision = 1
	m.item = draft
	return draft, nil
}

func (m *editorialMemory) UpdateArticle(_ context.Context, draft ManagedArticle, _ domain.ArticleKind) (ManagedArticle, error) {
	if m.item.Revision != draft.Revision || m.item.Article.Status != draft.Article.Status {
		return ManagedArticle{}, ErrConflict
	}
	draft.Revision++
	m.item = draft
	return draft, nil
}

func (m *editorialMemory) UpdateReview(_ context.Context, _ domain.ArticleID, revision int64, status domain.ArticleStatus, note string) error {
	if m.item.Revision != revision {
		return ErrConflict
	}
	m.item.Article.Status = status
	m.item.Article.ReviewNote = note
	m.item.Revision++
	return nil
}
