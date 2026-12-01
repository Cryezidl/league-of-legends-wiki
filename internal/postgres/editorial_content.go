package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"runeterra-wiki/internal/domain"
	"runeterra-wiki/internal/usecase"
)

// articleImageReference is shared by the public and editorial image lookups.
const articleImageReference = `
		a.character_profile @> jsonb_build_object('abilities', jsonb_build_array(jsonb_build_object('image_id', m.id)))
		OR a.character_profile @> jsonb_build_object('biography', jsonb_build_array(jsonb_build_object('image_id', m.id)))
		OR a.region_details @> jsonb_build_object('symbol_id', m.id)`

func (s *Store) FindAttachment(ctx context.Context, id domain.ArticleID, mediaID domain.MediaID, status domain.ArticleStatus) (domain.MediaAsset, error) {
	const query = `
		SELECT m.id, m.kind, m.title, m.source_url, coalesce(m.storage_key, ''), coalesce(m.youtube_video_id, '')
		FROM articles a CROSS JOIN media m
		WHERE a.id = $1 AND m.id = $2 AND a.status = $3
		  AND (EXISTS (SELECT 1 FROM article_media am WHERE am.article_id = a.id AND am.media_id = m.id)
		       OR (m.kind = 'image' AND (` + articleImageReference + `)))`
	var asset domain.MediaAsset
	err := s.pool.QueryRow(ctx, query, id, mediaID, status).Scan(
		&asset.ID, &asset.Kind, &asset.Title, &asset.SourceURL, &asset.StorageKey, &asset.YouTubeVideoID,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.MediaAsset{}, usecase.ErrNotFound
	}
	if err != nil {
		return domain.MediaAsset{}, fmt.Errorf("get editorial attachment: %w", err)
	}
	return asset, nil
}

func readDraftAttachments(ctx context.Context, tx pgx.Tx, item *usecase.ManagedArticle) error {
	const linksQuery = `
		SELECT r.target_article_id, r.kind, r.label, target.title
		FROM article_relations r JOIN articles target ON target.id = r.target_article_id
		WHERE r.owner_article_id = $1 ORDER BY r.kind, r.target_article_id`
	rows, err := tx.Query(ctx, linksQuery, item.Article.ID)
	if err != nil {
		return err
	}
	item.Links, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (usecase.DraftLink, error) {
		var link usecase.DraftLink
		err := row.Scan(&link.TargetID, &link.Kind, &link.Label, &link.TargetTitle)
		return link, err
	})
	if err != nil {
		return err
	}

	const mediaQuery = `
		SELECT media_id, caption, position FROM article_media
		WHERE article_id = $1 ORDER BY position, media_id`
	rows, err = tx.Query(ctx, mediaQuery, item.Article.ID)
	if err != nil {
		return err
	}
	item.Media, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (usecase.DraftMedia, error) {
		var item usecase.DraftMedia
		err := row.Scan(&item.MediaID, &item.Caption, &item.Position)
		return item, err
	})
	return err
}

func writeDraftContent(ctx context.Context, tx pgx.Tx, draft usecase.ManagedArticle, replace bool) error {
	if err := validateArticleReferences(ctx, tx, draft); err != nil {
		return err
	}
	if err := validateBiographyEvents(ctx, tx, draft.Profile); err != nil {
		return err
	}
	if err := validateArticleImages(ctx, tx, draft); err != nil {
		return err
	}
	id := draft.Article.ID
	var batch pgx.Batch
	if replace {
		batch.Queue("DELETE FROM article_relations WHERE owner_article_id = $1", id)
		batch.Queue("DELETE FROM article_media WHERE article_id = $1", id)
		batch.Queue("DELETE FROM event_details WHERE article_id = $1", id)
		batch.Queue("DELETE FROM map_markers WHERE article_id = $1", id)
	}
	for _, link := range draft.Links {
		batch.Queue(`
			INSERT INTO article_relations (owner_article_id, target_article_id, kind, label)
			VALUES ($1, $2, $3, $4)`, id, link.TargetID, link.Kind, link.Label)
	}
	for _, item := range draft.Media {
		batch.Queue(`
			INSERT INTO article_media (article_id, media_id, caption, position)
			VALUES ($1, $2, $3, $4)`, id, item.MediaID, item.Caption, item.Position)
	}
	if draft.Event != nil {
		batch.Queue(`
			INSERT INTO event_details (article_id, time_label, timeline_order)
			VALUES ($1, $2, $3)`, id, draft.Event.TimeLabel, draft.Event.Order)
	}
	if draft.Marker != nil {
		batch.Queue(`
			INSERT INTO map_markers (article_id, x, y)
			VALUES ($1, $2, $3)`, id, draft.Marker.X, draft.Marker.Y)
	}
	if batch.Len() == 0 {
		return nil
	}
	return tx.SendBatch(ctx, &batch).Close()
}

func validateArticleImages(ctx context.Context, tx pgx.Tx, draft usecase.ManagedArticle) error {
	var ids []int64
	if profile := draft.Profile; profile != nil {
		for _, ability := range profile.Abilities {
			if ability.ImageID != nil {
				ids = append(ids, int64(*ability.ImageID))
			}
		}
		for _, stage := range profile.Biography {
			if stage.ImageID != nil {
				ids = append(ids, int64(*stage.ImageID))
			}
		}
	}
	if region := draft.RegionDetails; region != nil && region.SymbolID != nil {
		ids = append(ids, int64(*region.SymbolID))
	}
	if len(ids) == 0 {
		return nil
	}
	var invalid bool
	err := tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM unnest($1::bigint[]) AS asset(id)
			WHERE NOT EXISTS (SELECT 1 FROM media m WHERE m.id = asset.id AND m.kind = 'image')
		)`, ids).Scan(&invalid)
	if err != nil {
		return err
	}
	if invalid {
		return fmt.Errorf("%w: article illustration must be a stored image", usecase.ErrInvalidInput)
	}
	return nil
}

func validateBiographyEvents(ctx context.Context, tx pgx.Tx, profile *domain.CharacterProfile) error {
	if profile == nil {
		return nil
	}
	var slugs []string
	for _, stage := range profile.Biography {
		if stage.EventSlug != "" {
			slugs = append(slugs, stage.EventSlug)
		}
	}
	if len(slugs) == 0 {
		return nil
	}
	var invalid bool
	err := tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM unnest($1::text[]) AS event(slug)
			WHERE NOT EXISTS (SELECT 1 FROM published_articles a WHERE a.slug = event.slug AND a.kind = 'event')
		)`, slugs).Scan(&invalid)
	if err != nil {
		return err
	}
	if invalid {
		return usecase.ErrBiographyEvent
	}
	return nil
}

func validateArticleReferences(ctx context.Context, tx pgx.Tx, draft usecase.ManagedArticle) error {
	ids := make([]int64, 0, len(draft.Links)+1)
	kinds := make([]string, 0, cap(ids))
	if draft.Article.RegionID != nil {
		ids = append(ids, int64(*draft.Article.RegionID))
		kinds = append(kinds, string(domain.KindRegion))
	}
	for _, link := range draft.Links {
		var kind domain.ArticleKind
		switch link.Kind {
		case domain.RelationCharacterRegion, domain.RelationEventRegion:
			kind = domain.KindRegion
		case domain.RelationCharacterRelationship, domain.RelationEventParticipation,
			domain.RelationRegionRepresentative, domain.RelationRegionRelatedCharacter:
			kind = domain.KindCharacter
		case domain.RelationEventLocation:
			kind = domain.KindLocation
		case domain.RelationRegionConnection:
			// A general region connection can target any article kind.
		default:
			return fmt.Errorf("%w: unknown article link kind", usecase.ErrInvalidInput)
		}
		ids = append(ids, int64(link.TargetID))
		kinds = append(kinds, string(kind))
	}
	if len(ids) == 0 {
		return nil
	}

	// Lock targets before checking their kinds so they cannot change before the new references commit.
	if _, err := tx.Exec(ctx, "SELECT id FROM articles WHERE id = ANY($1::bigint[]) ORDER BY id FOR KEY SHARE", ids); err != nil {
		return err
	}

	const query = `
		SELECT expected.id, expected.kind
		FROM unnest($1::bigint[], $2::text[]) AS expected(id, kind)
		LEFT JOIN articles a ON a.id = expected.id
		WHERE a.id IS NULL OR (expected.kind <> '' AND a.kind <> expected.kind)
		LIMIT 1`
	var invalidID domain.ArticleID
	var expectedKind domain.ArticleKind
	err := tx.QueryRow(ctx, query, ids, kinds).Scan(&invalidID, &expectedKind)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if expectedKind == "" {
		return fmt.Errorf("%w: referenced article %d does not exist", usecase.ErrInvalidInput, invalidID)
	}
	return fmt.Errorf("%w: expected a %s article for reference %d", usecase.ErrInvalidInput, expectedKind, invalidID)
}
