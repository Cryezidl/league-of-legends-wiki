package usecase

import (
	"context"
	"errors"
	"strings"

	"runeterra-wiki/internal/domain"
)

type Role string

const (
	RoleEditor    Role = "editor"
	RoleModerator Role = "moderator"
)

var (
	ErrForbidden      = errors.New("operation is forbidden for this role")
	ErrConflict       = errors.New("article has changed since it was opened")
	ErrDraftKindInUse = errors.New("draft type is used by other articles")
)

type ManagedSummary struct {
	ArticleCard
	ID       domain.ArticleID
	Revision int64
}

type ArticleReference struct {
	ArticleCard
	ID domain.ArticleID
}

type ManagedArticle struct {
	Article         domain.Article
	Revision        int64
	Links           []DraftLink
	Media           []DraftMedia
	Event           *EventTiming
	Marker          *MarkerPosition
	Profile         *domain.CharacterProfile
	RegionDetails   *domain.RegionDetails
	ItemDetails     *domain.ItemDetails
	EventReferences []domain.EventReference
}

// EditorialStore returns ErrNotFound for missing articles. Article writes are
// atomic. New articles start at revision 1, and every successful edit or
// status change increments the revision.
type EditorialStore interface {
	ListByStatus(ctx context.Context, status domain.ArticleStatus, page Page) ([]ManagedSummary, error)
	Find(ctx context.Context, id domain.ArticleID) (ManagedArticle, error)
	FindReference(ctx context.Context, slug string) (ArticleReference, error)
	FindAttachment(ctx context.Context, id domain.ArticleID, mediaID domain.MediaID, status domain.ArticleStatus) (domain.MediaAsset, error)
	// InsertDraft and UpdateArticle validate reference existence, target article kinds,
	// and slug uniqueness before saving the article and its draft content together.
	InsertDraft(ctx context.Context, draft ManagedArticle) (ManagedArticle, error)
	// UpdateArticle replaces this article's own links while preserving links owned
	// by other articles. It returns ErrConflict on a revision or status mismatch.
	UpdateArticle(ctx context.Context, article ManagedArticle, previousKind domain.ArticleKind) (ManagedArticle, error)
	// UpdateReview compares the revision and updates only status and review note.
	// A stale revision returns ErrConflict.
	UpdateReview(ctx context.Context, id domain.ArticleID, revision int64, status domain.ArticleStatus, note string) error
	InsertMedia(ctx context.Context, asset domain.MediaAsset) (domain.MediaAsset, error)
}

type Editorial struct {
	store EditorialStore
}

func NewEditorial(store EditorialStore) Editorial {
	return Editorial{store: store}
}

func (s Editorial) Reference(ctx context.Context, role Role, slug string) (ArticleReference, error) {
	if role != RoleEditor {
		return ArticleReference{}, ErrForbidden
	}
	slug = strings.TrimSpace(slug)
	if slug == "" {
		return ArticleReference{}, ErrInvalidInput
	}
	return s.store.FindReference(ctx, slug)
}

// Role arguments come from the authenticated caller at the transport boundary.
func (s Editorial) Queue(ctx context.Context, role Role, page Page) ([]ManagedSummary, error) {
	status, err := queueStatus(role)
	if err != nil {
		return nil, err
	}
	page, err = page.normalized()
	if err != nil {
		return nil, err
	}
	return s.store.ListByStatus(ctx, status, page)
}

func (s Editorial) Article(ctx context.Context, role Role, id domain.ArticleID) (ManagedArticle, error) {
	status, err := queueStatus(role)
	if err != nil {
		return ManagedArticle{}, err
	}
	if id <= 0 {
		return ManagedArticle{}, ErrInvalidInput
	}
	item, err := s.store.Find(ctx, id)
	if err != nil {
		return ManagedArticle{}, err
	}
	if item.Article.Status != status {
		return ManagedArticle{}, ErrNotFound
	}
	return item, nil
}

func (s Editorial) Attachment(ctx context.Context, role Role, id domain.ArticleID, mediaID domain.MediaID) (domain.MediaAsset, error) {
	status, err := queueStatus(role)
	if err != nil {
		return domain.MediaAsset{}, err
	}
	if id <= 0 || mediaID <= 0 {
		return domain.MediaAsset{}, ErrInvalidInput
	}
	asset, err := s.store.FindAttachment(ctx, id, mediaID, status)
	if role == RoleEditor && errors.Is(err, ErrNotFound) {
		return s.store.FindAttachment(ctx, id, mediaID, domain.StatusPublished)
	}
	return asset, err
}

func queueStatus(role Role) (domain.ArticleStatus, error) {
	switch role {
	case RoleEditor:
		return domain.StatusDraft, nil
	case RoleModerator:
		return domain.StatusInReview, nil
	default:
		return "", ErrForbidden
	}
}

func (s Editorial) CreateDraft(ctx context.Context, role Role, input DraftInput) (ManagedArticle, error) {
	if role != RoleEditor {
		return ManagedArticle{}, ErrForbidden
	}
	draft, err := input.prepare(0)
	if err != nil {
		return ManagedArticle{}, err
	}
	return s.store.InsertDraft(ctx, draft)
}

func (s Editorial) EditDraft(ctx context.Context, role Role, id domain.ArticleID, revision int64, input DraftInput) (ManagedArticle, error) {
	if role != RoleEditor {
		return ManagedArticle{}, ErrForbidden
	}
	current, err := s.loadRevision(ctx, id, revision)
	if err != nil {
		return ManagedArticle{}, err
	}
	if current.Article.Status != domain.StatusDraft {
		return ManagedArticle{}, domain.ErrInvalidTransition
	}
	if input.Kind == current.Article.Kind {
		if input.RegionDetails == nil {
			input.RegionDetails = current.RegionDetails
		}
		if input.ItemDetails == nil {
			input.ItemDetails = current.ItemDetails
		}
		if input.EventReferences == nil {
			input.EventReferences = current.EventReferences
		}
	}
	draft, err := input.prepare(id)
	if err != nil {
		return ManagedArticle{}, err
	}
	draft.Article.ReviewNote = current.Article.ReviewNote
	draft.Revision = revision
	return s.store.UpdateArticle(ctx, draft, current.Article.Kind)
}

func (s Editorial) Submit(ctx context.Context, role Role, id domain.ArticleID, revision int64) error {
	if role != RoleEditor {
		return ErrForbidden
	}
	return s.transition(ctx, id, revision, (*domain.Article).SubmitForReview)
}

func (s Editorial) Return(ctx context.Context, role Role, id domain.ArticleID, revision int64, note string) error {
	if role != RoleModerator {
		return ErrForbidden
	}
	return s.transition(ctx, id, revision, func(article *domain.Article) error {
		return article.ReturnToDraft(note)
	})
}

func (s Editorial) Publish(ctx context.Context, role Role, id domain.ArticleID, revision int64) error {
	if role != RoleModerator {
		return ErrForbidden
	}
	return s.transition(ctx, id, revision, (*domain.Article).Publish)
}

func (s Editorial) loadRevision(ctx context.Context, id domain.ArticleID, revision int64) (ManagedArticle, error) {
	if id <= 0 || revision <= 0 {
		return ManagedArticle{}, ErrInvalidInput
	}
	item, err := s.store.Find(ctx, id)
	if err != nil {
		return ManagedArticle{}, err
	}
	if item.Revision != revision {
		return ManagedArticle{}, ErrConflict
	}
	return item, nil
}

func (s Editorial) transition(ctx context.Context, id domain.ArticleID, revision int64, change func(*domain.Article) error) error {
	item, err := s.loadRevision(ctx, id, revision)
	if err != nil {
		return err
	}
	if err := change(&item.Article); err != nil {
		return err
	}
	return s.store.UpdateReview(ctx, id, revision, item.Article.Status, item.Article.ReviewNote)
}
