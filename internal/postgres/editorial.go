package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"runeterra-wiki/internal/domain"
	"runeterra-wiki/internal/usecase"
)

var _ usecase.EditorialStore = (*Store)(nil)

func (s *Store) FindReference(ctx context.Context, slug string) (usecase.ArticleReference, error) {
	const query = `
		SELECT id, slug, title, kind FROM articles
		WHERE slug = $1 AND status IN ('draft', 'published')`
	var ref usecase.ArticleReference
	err := s.pool.QueryRow(ctx, query, slug).Scan(&ref.ID, &ref.Slug, &ref.Title, &ref.Kind)
	if errors.Is(err, pgx.ErrNoRows) {
		return usecase.ArticleReference{}, usecase.ErrNotFound
	}
	if err != nil {
		return usecase.ArticleReference{}, fmt.Errorf("find editorial reference: %w", err)
	}
	return ref, nil
}

func (s *Store) ListByStatus(ctx context.Context, status domain.ArticleStatus, page usecase.Page) ([]usecase.ManagedSummary, error) {
	const query = `
		SELECT id, slug, title, kind, revision
		FROM articles WHERE status = $1
		ORDER BY id LIMIT $2 OFFSET $3`
	rows, err := s.pool.Query(ctx, query, status, page.Limit, page.Offset)
	if err != nil {
		return nil, fmt.Errorf("list articles by status: %w", err)
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (usecase.ManagedSummary, error) {
		var item usecase.ManagedSummary
		err := row.Scan(&item.ID, &item.Slug, &item.Title, &item.Kind, &item.Revision)
		return item, err
	})
	if err != nil {
		return nil, fmt.Errorf("read editorial queue: %w", err)
	}
	return items, nil
}

func (s *Store) Find(ctx context.Context, id domain.ArticleID) (usecase.ManagedArticle, error) {
	const query = `
		SELECT a.id, a.kind, a.slug, a.title, a.body, a.status, a.review_note, a.region_id, a.revision,
		       e.time_label, e.timeline_order, m.x, m.y, a.character_profile, a.region_details, a.item_details, a.event_references
		FROM articles a
		LEFT JOIN event_details e ON e.article_id = a.id
		LEFT JOIN map_markers m ON m.article_id = a.id
		WHERE a.id = $1`
	var item usecase.ManagedArticle
	options := pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}
	err := pgx.BeginTxFunc(ctx, s.pool, options, func(tx pgx.Tx) error {
		a := &item.Article
		var timeLabel *string
		var order *int
		var x, y *float64
		err := tx.QueryRow(ctx, query, id).Scan(
			&a.ID, &a.Kind, &a.Slug, &a.Title, &a.Body, &a.Status, &a.ReviewNote, &a.RegionID, &item.Revision,
			&timeLabel, &order, &x, &y, &item.Profile, &item.RegionDetails, &item.ItemDetails, &item.EventReferences,
		)
		if errors.Is(err, pgx.ErrNoRows) {
			return usecase.ErrNotFound
		}
		if err != nil {
			return err
		}
		if timeLabel != nil {
			item.Event = &usecase.EventTiming{TimeLabel: *timeLabel, Order: order}
		}
		if x != nil && y != nil {
			item.Marker = &usecase.MarkerPosition{X: *x, Y: *y}
		}
		return readDraftAttachments(ctx, tx, &item)
	})
	if err != nil {
		return usecase.ManagedArticle{}, fmt.Errorf("get editorial article %d: %w", id, err)
	}
	return item, nil
}

func (s *Store) InsertDraft(ctx context.Context, draft usecase.ManagedArticle) (usecase.ManagedArticle, error) {
	const query = `
		INSERT INTO articles (kind, slug, title, body, region_id, character_profile, region_details, item_details, event_references)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id, revision, status, review_note`
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		a := &draft.Article
		if err := tx.QueryRow(ctx, query, a.Kind, a.Slug, a.Title, a.Body, a.RegionID,
			draft.Profile, draft.RegionDetails, draft.ItemDetails, draft.EventReferences).
			Scan(&a.ID, &draft.Revision, &a.Status, &a.ReviewNote); err != nil {
			return err
		}
		return writeDraftContent(ctx, tx, draft, false)
	})
	if err != nil {
		return usecase.ManagedArticle{}, fmt.Errorf("insert draft: %w", constraintError(err))
	}
	return draft, nil
}

func (s *Store) UpdateArticle(ctx context.Context, draft usecase.ManagedArticle, previousKind domain.ArticleKind) (usecase.ManagedArticle, error) {
	const query = `
		UPDATE articles
		SET slug = $3, title = $4, body = $5, region_id = $6, kind = $7, revision = revision + 1,
		    character_profile = CASE WHEN $7 = 'character' THEN coalesce(
		        $8::jsonb || CASE WHEN character_profile ? '_legacy'
		            THEN jsonb_build_object('_legacy', character_profile->'_legacy') ELSE '{}' END,
		        character_profile) ELSE NULL END,
		    region_details = $11, item_details = $12, event_references = $13
		WHERE id = $1 AND revision = $2 AND status = $9 AND status IN ('draft', 'published') AND kind = $10
		  AND (status = 'draft' OR kind = $7)
		RETURNING revision, status, review_note, character_profile`
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		a := &draft.Article
		if previousKind != a.Kind {
			if err := lockDraftForKindChange(ctx, tx, a.ID, draft.Revision); err != nil {
				return err
			}
		}
		err := tx.QueryRow(ctx, query, a.ID, draft.Revision, a.Slug, a.Title, a.Body, a.RegionID, a.Kind, draft.Profile,
			a.Status, previousKind, draft.RegionDetails, draft.ItemDetails, draft.EventReferences).
			Scan(&draft.Revision, &a.Status, &a.ReviewNote, &draft.Profile)
		if errors.Is(err, pgx.ErrNoRows) {
			return usecase.ErrConflict
		}
		if err != nil {
			return err
		}
		return writeDraftContent(ctx, tx, draft, true)
	})
	if err != nil {
		return usecase.ManagedArticle{}, fmt.Errorf("update article: %w", constraintError(err))
	}
	return draft, nil
}

func lockDraftForKindChange(ctx context.Context, tx pgx.Tx, id domain.ArticleID, revision int64) error {
	var locked domain.ArticleID
	err := tx.QueryRow(ctx, `
		SELECT id FROM articles
		WHERE id = $1 AND revision = $2 AND status = 'draft'
		FOR UPDATE`, id, revision).Scan(&locked)
	if errors.Is(err, pgx.ErrNoRows) {
		return usecase.ErrConflict
	}
	if err != nil {
		return err
	}
	var referenced bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM article_relations WHERE target_article_id = $1)
		    OR EXISTS (SELECT 1 FROM articles WHERE region_id = $1)`, id).Scan(&referenced); err != nil {
		return err
	}
	if referenced {
		return usecase.ErrDraftKindInUse
	}
	return nil
}

func (s *Store) UpdateReview(ctx context.Context, id domain.ArticleID, revision int64, status domain.ArticleStatus, note string) error {
	var previous domain.ArticleStatus
	switch status {
	case domain.StatusInReview:
		previous = domain.StatusDraft
	case domain.StatusDraft, domain.StatusPublished:
		previous = domain.StatusInReview
	default:
		return domain.ErrInvalidTransition
	}
	const query = `
		UPDATE articles SET status = $3, review_note = $4, revision = revision + 1
		WHERE id = $1 AND revision = $2 AND status = $5`
	result, err := s.pool.Exec(ctx, query, id, revision, status, note, previous)
	if err != nil {
		return fmt.Errorf("update article review: %w", err)
	}
	if result.RowsAffected() == 0 {
		return usecase.ErrConflict
	}
	return nil
}

func (s *Store) InsertMedia(ctx context.Context, asset domain.MediaAsset) (domain.MediaAsset, error) {
	// Reuse existing videos when an editor attaches the same clip elsewhere.
	const query = `
		INSERT INTO media (kind, title, source_url, storage_key, youtube_video_id)
		VALUES ($1, $2, $3, nullif($4, ''), nullif($5, ''))
		ON CONFLICT (youtube_video_id) DO UPDATE SET youtube_video_id = EXCLUDED.youtube_video_id
		RETURNING id, kind, title, source_url, coalesce(storage_key, ''), coalesce(youtube_video_id, '')`
	err := s.pool.QueryRow(ctx, query, asset.Kind, asset.Title, asset.SourceURL, asset.StorageKey, asset.YouTubeVideoID).
		Scan(&asset.ID, &asset.Kind, &asset.Title, &asset.SourceURL, &asset.StorageKey, &asset.YouTubeVideoID)
	if err != nil {
		return domain.MediaAsset{}, fmt.Errorf("insert media: %w", constraintError(err))
	}
	return asset, nil
}

func constraintError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "40P01":
			return usecase.ErrConflict
		case "23505":
			if pgErr.ConstraintName == "articles_slug_key" {
				return fmt.Errorf("%w: article slug already exists", usecase.ErrInvalidInput)
			}
			return fmt.Errorf("%w: duplicate data", usecase.ErrInvalidInput)
		case "23503":
			return fmt.Errorf("%w: referenced article or media does not exist", usecase.ErrInvalidInput)
		case "23502", "23514":
			return fmt.Errorf("%w: invalid article or media data", usecase.ErrInvalidInput)
		}
	}
	return err
}
