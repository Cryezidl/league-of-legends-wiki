package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"runeterra-wiki/internal/domain"
	"runeterra-wiki/internal/usecase"
)

type Store struct {
	pool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

var _ usecase.PublishedReader = (*Store)(nil)

const articleCoverImage = `coalesce(CASE WHEN a.kind IN ('character', 'item') THEN (
	SELECT am.media_id
	FROM article_media am JOIN media m ON m.id = am.media_id
	WHERE am.article_id = a.id AND m.kind = 'image'
	ORDER BY am.position, am.media_id
	LIMIT 1
) END, 0)`

func (s *Store) SearchPublished(ctx context.Context, filter usecase.ArticleFilter) ([]usecase.ArticleCard, error) {
	const query = `
		WITH input AS (SELECT lower($1::text COLLATE pg_catalog.pg_unicode_fast) AS literal),
		search AS (SELECT literal, websearch_to_tsquery('pg_catalog.russian', literal) AS terms FROM input)
		SELECT a.slug, a.title, a.kind, ` + articleCoverImage + `
		FROM published_articles a CROSS JOIN search
		WHERE (search.literal = '' OR a.search_document @@ search.terms
		       OR strpos(lower(a.title COLLATE pg_catalog.pg_unicode_fast), search.literal) > 0
		       OR strpos(lower(a.slug), search.literal) > 0
		       OR strpos(lower(a.body COLLATE pg_catalog.pg_unicode_fast), search.literal) > 0)
		  AND ($2 = '' OR a.kind = $2)
		  AND ($3 = '' OR EXISTS (
			SELECT 1 FROM published_article_regions membership
			JOIN published_articles region ON region.id = membership.region_id
			WHERE membership.article_id = a.id AND region.slug = $3
		  ))
		ORDER BY ts_rank(a.search_document, search.terms) DESC, lower(a.title), a.id
		LIMIT $4 OFFSET $5`
	rows, err := s.pool.Query(ctx, query, filter.Query, filter.Kind, filter.RegionSlug, filter.Page.Limit, filter.Page.Offset)
	if err != nil {
		return nil, fmt.Errorf("search published articles: %w", err)
	}
	cards, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (usecase.ArticleCard, error) {
		var card usecase.ArticleCard
		err := row.Scan(&card.Slug, &card.Title, &card.Kind, &card.CoverImage)
		return card, err
	})
	if err != nil {
		return nil, fmt.Errorf("read search results: %w", err)
	}
	return cards, nil
}

func (s *Store) PublishedArticle(ctx context.Context, slug string) (usecase.ArticlePage, error) {
	var page usecase.ArticlePage
	// Related articles and media must be read from the same snapshot as the article.
	options := pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}
	err := pgx.BeginTxFunc(ctx, s.pool, options, func(tx pgx.Tx) error {
		const query = `
			SELECT a.id, a.slug, a.title, a.kind, a.body, region.slug, region.title,
			       details.character_profile, details.region_details, details.item_details, details.event_references
			FROM published_articles a
			JOIN articles details ON details.id = a.id
			LEFT JOIN published_articles region ON region.id = a.region_id AND region.kind = 'region'
			WHERE a.slug = $1`
		var id domain.ArticleID
		var regionSlug, regionTitle *string
		err := tx.QueryRow(ctx, query, slug).Scan(
			&id, &page.Article.Slug, &page.Article.Title, &page.Article.Kind, &page.Body,
			&regionSlug, &regionTitle, &page.Profile, &page.RegionDetails, &page.ItemDetails, &page.EventReferences,
		)
		if errors.Is(err, pgx.ErrNoRows) {
			return usecase.ErrNotFound
		}
		if err != nil {
			return err
		}
		if regionSlug != nil {
			page.Region = &usecase.ArticleCard{Slug: *regionSlug, Title: *regionTitle, Kind: domain.KindRegion}
		}

		page.Related, err = relatedArticles(ctx, tx, id)
		if err != nil {
			return err
		}
		page.Media, err = articleMedia(ctx, tx, id)
		return err
	})
	if err != nil {
		return usecase.ArticlePage{}, fmt.Errorf("get published article %q: %w", slug, err)
	}
	return page, nil
}

func relatedArticles(ctx context.Context, tx pgx.Tx, articleID domain.ArticleID) ([]usecase.RelatedArticle, error) {
	const query = `
		WITH neighbors AS (
			SELECT to_id AS article_id, kind, label, false AS incoming
			FROM published_relations WHERE from_id = $1 AND kind <> $3
			UNION ALL
			SELECT from_id, kind, label, true
			FROM published_relations WHERE to_id = $1 AND kind <> $3
			UNION ALL
			SELECT a.id, $2, '', true
			FROM published_articles a WHERE a.region_id = $1 AND a.kind = 'location'
			UNION ALL
			SELECT a.id, $3, coalesce(r.label, ''), true
			FROM published_article_regions membership
			JOIN published_articles a ON a.id = membership.article_id
			LEFT JOIN published_relations r ON r.from_id = a.id AND r.to_id = membership.region_id AND r.kind = $3
			WHERE membership.region_id = $1 AND a.kind = 'event'
			UNION ALL
			SELECT membership.region_id, $3, coalesce(r.label, ''), false
			FROM published_article_regions membership
			JOIN published_articles a ON a.id = membership.article_id
			LEFT JOIN published_relations r ON r.from_id = a.id AND r.to_id = membership.region_id AND r.kind = $3
			WHERE membership.article_id = $1 AND a.kind = 'event'
		)
		SELECT a.slug, a.title, a.kind, n.kind, n.label, n.incoming, ` + articleCoverImage + `
		FROM neighbors n JOIN published_articles a ON a.id = n.article_id
		ORDER BY a.kind, lower(a.title), a.id, n.kind, n.incoming`
	rows, err := tx.Query(ctx, query, articleID, domain.RelationLocationRegion, domain.RelationEventRegion)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (usecase.RelatedArticle, error) {
		var item usecase.RelatedArticle
		err := row.Scan(&item.Article.Slug, &item.Article.Title, &item.Article.Kind, &item.Kind, &item.Label, &item.Incoming, &item.Article.CoverImage)
		return item, err
	})
}

func articleMedia(ctx context.Context, tx pgx.Tx, articleID domain.ArticleID) ([]usecase.MediaItem, error) {
	const query = `
		SELECT m.id, m.kind, m.title, m.source_url, coalesce(m.storage_key, ''),
		       coalesce(m.youtube_video_id, ''), am.caption, am.position
		FROM article_media am JOIN media m ON m.id = am.media_id
		WHERE am.article_id = $1
		ORDER BY am.position, m.id`
	rows, err := tx.Query(ctx, query, articleID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (usecase.MediaItem, error) {
		var item usecase.MediaItem
		asset := &item.Asset
		err := row.Scan(&asset.ID, &asset.Kind, &asset.Title, &asset.SourceURL,
			&asset.StorageKey, &asset.YouTubeVideoID, &item.Caption, &item.Position)
		return item, err
	})
}

func (s *Store) PublishedTimeline(ctx context.Context, filter usecase.TimelineFilter) ([]usecase.TimelineEntry, error) {
	const query = `
		SELECT a.slug, a.title, a.kind, coalesce(e.time_label, ''), e.timeline_order
		FROM published_articles a
		LEFT JOIN event_details e ON e.article_id = a.id
		WHERE a.kind = 'event'
		  AND ($1 = '' OR EXISTS (
			SELECT 1 FROM published_article_regions membership
			JOIN published_articles region ON region.id = membership.region_id
			WHERE membership.article_id = a.id AND region.slug = $1
		  ))
		  AND ($2 = '' OR EXISTS (
			SELECT 1 FROM published_relations r
			JOIN published_articles champion ON champion.id = r.from_id AND champion.kind = 'character'
			WHERE r.to_id = a.id AND r.kind = 'event_participation' AND champion.slug = $2
		  ))
		ORDER BY e.timeline_order NULLS LAST, lower(a.title), a.id
		LIMIT $3 OFFSET $4`
	rows, err := s.pool.Query(ctx, query, filter.RegionSlug, filter.CharacterSlug, filter.Page.Limit, filter.Page.Offset)
	if err != nil {
		return nil, fmt.Errorf("get published timeline: %w", err)
	}
	entries, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (usecase.TimelineEntry, error) {
		var entry usecase.TimelineEntry
		err := row.Scan(&entry.Article.Slug, &entry.Article.Title, &entry.Article.Kind, &entry.TimeLabel, &entry.Order)
		return entry, err
	})
	if err != nil {
		return nil, fmt.Errorf("read published timeline: %w", err)
	}
	return entries, nil
}

func (s *Store) PublishedMapPoints(ctx context.Context, regionSlug string) ([]usecase.MapPoint, error) {
	const query = `
		SELECT a.slug, a.title, a.kind, m.x, m.y
		FROM map_markers m JOIN published_articles a ON a.id = m.article_id
		WHERE a.kind IN ('region', 'location')
		  AND ($1 = '' OR EXISTS (
			SELECT 1 FROM published_article_regions membership
			JOIN published_articles region ON region.id = membership.region_id
			WHERE membership.article_id = a.id AND region.slug = $1
		  ))
		ORDER BY a.kind DESC, lower(a.title), a.id`
	rows, err := s.pool.Query(ctx, query, regionSlug)
	if err != nil {
		return nil, fmt.Errorf("get published map markers: %w", err)
	}
	points, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (usecase.MapPoint, error) {
		var point usecase.MapPoint
		err := row.Scan(&point.Article.Slug, &point.Article.Title, &point.Article.Kind, &point.X, &point.Y)
		return point, err
	})
	if err != nil {
		return nil, fmt.Errorf("read published map markers: %w", err)
	}
	return points, nil
}

func (s *Store) PublishedFileKey(ctx context.Context, id domain.MediaID) (string, error) {
	const query = `
		SELECT m.storage_key FROM media m
		WHERE m.id = $1 AND m.kind IN ('image', 'model') AND (
			EXISTS (SELECT 1 FROM article_media am JOIN published_articles a ON a.id = am.article_id WHERE am.media_id = m.id)
			OR (m.kind = 'image' AND EXISTS (SELECT 1 FROM articles a WHERE a.status = 'published' AND (` + articleImageReference + `)))
		)`
	var key string
	err := s.pool.QueryRow(ctx, query, id).Scan(&key)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", usecase.ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("get published media file %d: %w", id, err)
	}
	return key, nil
}
