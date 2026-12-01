package postgres_test

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"runeterra-wiki/internal/domain"
	"runeterra-wiki/internal/postgres"
	"runeterra-wiki/internal/usecase"
)

func TestPublishedReader(t *testing.T) {
	pool := integrationPool(t)
	applySQL(t, pool, "migrations", "0001_init.sql")
	applySQL(t, pool, "migrations", "0002_article_media_lookup.sql")
	applySQL(t, pool, "migrations", "0004_character_profile.sql")
	applySQL(t, pool, "migrations", "0006_wiki_article_details.sql")
	applySQL(t, pool, "demo.sql")
	applySQL(t, pool, "demo.sql")
	ctx := t.Context()
	const fixtures = `
		INSERT INTO articles (kind, slug, title, status)
		VALUES
			('event', 'undated-event', 'Событие без даты', 'published'),
			('region', 'hidden-region', 'Закрытый регион', 'in_review'),
			('character', 'hidden-character', 'Персонаж на проверке', 'in_review');
		INSERT INTO articles (kind, slug, title, status, region_id)
		SELECT 'location', 'hidden-location', 'Скрытое место', 'draft', id
		FROM articles WHERE slug = 'demacia';
		INSERT INTO articles (kind, slug, title, status, region_id)
		SELECT 'location', 'visible-location', 'Открытое место', 'published', id
		FROM articles WHERE slug = 'hidden-region';
		INSERT INTO article_relations (owner_article_id, target_article_id, kind)
		SELECT event_article.id, champion.id, 'event_participation'
		FROM articles event_article CROSS JOIN articles champion
		WHERE event_article.slug = 'sylas-escape' AND champion.slug = 'hidden-character';
		INSERT INTO map_markers (article_id, x, y)
		SELECT id, 0.5, 0.5 FROM articles WHERE slug IN ('hidden-location', 'visible-location');
		INSERT INTO media (kind, storage_key)
		VALUES ('image', 'AAAA.png'), ('image', 'BBBB.png'), ('image', 'CCCC.png');
		INSERT INTO article_media (article_id, media_id)
		SELECT a.id, m.id FROM articles a CROSS JOIN media m
		WHERE a.slug = 'demo-unpublished-event' AND m.storage_key IN ('AAAA.png', 'BBBB.png')
		   OR a.slug = 'demacia' AND m.storage_key = 'AAAA.png';`
	if _, err := pool.Exec(ctx, fixtures); err != nil {
		t.Fatal(err)
	}
	service := usecase.NewPublic(postgres.New(pool))

	t.Run("search title and body", func(t *testing.T) {
		for query, want := range map[string][]string{
			"лЮкС":     {"lux", "sylas-escape"},
			"петрицит": {"great-city-of-demacia"},
			"черновик": {},
		} {
			filter := usecase.ArticleFilter{Query: query}
			cards, err := service.Search(ctx, filter)
			assertSlugs(t, cards, err, want...)
		}
	})

	t.Run("filter before pagination", func(t *testing.T) {
		cards, err := service.Search(ctx, usecase.ArticleFilter{
			Kind: domain.KindCharacter, RegionSlug: "demacia",
			Page: usecase.Page{Limit: 1, Offset: 1},
		})
		assertSlugs(t, cards, err, "sylas")
		cards, err = service.Search(ctx, usecase.ArticleFilter{RegionSlug: "hidden-region"})
		assertSlugs(t, cards, err)
	})

	t.Run("article and related content", func(t *testing.T) {
		for _, slug := range []string{"demo-unpublished-event", "hidden-character", "missing"} {
			if _, err := service.Article(ctx, slug); !errors.Is(err, usecase.ErrNotFound) {
				t.Fatalf("article %q error = %v; want ErrNotFound", slug, err)
			}
		}
		region, err := service.Article(ctx, "demacia")
		if err != nil {
			t.Fatal(err)
		}
		relations := map[string]domain.RelationKind{}
		for _, link := range region.Related {
			relations[link.Article.Slug] = link.Kind
		}
		want := map[string]domain.RelationKind{
			"lux":                   domain.RelationCharacterRegion,
			"sylas":                 domain.RelationCharacterRegion,
			"founding-of-demacia":   domain.RelationEventRegion,
			"sylas-escape":          domain.RelationEventRegion,
			"great-city-of-demacia": domain.RelationLocationRegion,
		}
		if !maps.Equal(relations, want) {
			t.Fatalf("regional relations = %v; want %v", relations, want)
		}
		lux, err := service.Article(ctx, "lux")
		if err != nil {
			t.Fatal(err)
		}
		if len(lux.Media) != 1 || lux.Media[0].Asset.YouTubeVideoID != "aR-KAldshAE" {
			t.Fatalf("Lux media = %+v", lux.Media)
		}
		for _, link := range lux.Related {
			if link.Article.Slug == "demo-unpublished-event" {
				t.Fatal("draft event leaked through related cards")
			}
		}
		location, err := service.Article(ctx, "visible-location")
		if err != nil || location.Region != nil {
			t.Fatalf("visible location = %+v, error = %v; want no hidden region", location, err)
		}
	})

	t.Run("timeline orders events and hides unpublished participants", func(t *testing.T) {
		cases := []struct {
			filter usecase.TimelineFilter
			want   []string
		}{
			{usecase.TimelineFilter{}, []string{"founding-of-demacia", "sylas-escape", "undated-event"}},
			{usecase.TimelineFilter{RegionSlug: "demacia"}, []string{"founding-of-demacia", "sylas-escape"}},
			{usecase.TimelineFilter{RegionSlug: "demacia", CharacterSlug: "lux"}, []string{"sylas-escape"}},
			{usecase.TimelineFilter{CharacterSlug: "hidden-character"}, nil},
		}
		for _, tc := range cases {
			entries, err := service.Timeline(ctx, tc.filter)
			cards := make([]usecase.ArticleCard, 0, len(entries))
			for _, entry := range entries {
				cards = append(cards, entry.Article)
				if entry.Article.Slug == "undated-event" && entry.Order != nil {
					t.Fatal("an unknown event order must remain null")
				}
			}
			assertSlugs(t, cards, err, tc.want...)
		}
	})

	t.Run("map filters by published region", func(t *testing.T) {
		points, err := service.MapPoints(ctx, "demacia")
		cards := make([]usecase.ArticleCard, 0, len(points))
		for _, point := range points {
			cards = append(cards, point.Article)
		}
		assertSlugs(t, cards, err, "demacia", "great-city-of-demacia")
		points, err = service.MapPoints(ctx, "hidden-region")
		if err != nil || len(points) != 0 {
			t.Fatalf("points for hidden region = %v, error = %v", points, err)
		}
	})

	t.Run("only images linked to a published article can be downloaded", func(t *testing.T) {
		for _, storageKey := range []string{"AAAA.png", "BBBB.png", "CCCC.png"} {
			var id domain.MediaID
			if err := pool.QueryRow(ctx, "SELECT id FROM media WHERE storage_key = $1", storageKey).Scan(&id); err != nil {
				t.Fatal(err)
			}
			key, err := service.ImageKey(ctx, id)
			if storageKey == "AAAA.png" {
				if key != storageKey || err != nil {
					t.Fatalf("published image = %q, error = %v", key, err)
				}
			} else if !errors.Is(err, usecase.ErrNotFound) {
				t.Fatalf("non-public image %q error = %v; want ErrNotFound", storageKey, err)
			}
		}
	})

	t.Run("character search exposes the first published portrait", func(t *testing.T) {
		if _, err := pool.Exec(ctx, `
			INSERT INTO article_media (article_id, media_id, position)
			SELECT a.id, m.id, CASE WHEN m.storage_key = 'BBBB.png' THEN 0 ELSE 1 END
			FROM articles a CROSS JOIN media m
			WHERE a.slug IN ('ashe', 'hidden-character') AND m.storage_key IN ('AAAA.png', 'BBBB.png')`); err != nil {
			t.Fatal(err)
		}
		var first domain.MediaID
		if err := pool.QueryRow(ctx, "SELECT id FROM media WHERE storage_key = 'BBBB.png'").Scan(&first); err != nil {
			t.Fatal(err)
		}
		cards, err := service.Search(ctx, usecase.ArticleFilter{Kind: domain.KindCharacter})
		assertSlugs(t, cards, err, "lux", "sylas", "ashe")
		for _, card := range cards {
			var want domain.MediaID
			if card.Slug == "ashe" {
				want = first
			}
			if card.CoverImage != want {
				t.Fatalf("portrait for %s = %d, want %d", card.Slug, card.CoverImage, want)
			}
		}
	})
}

func assertSlugs(t *testing.T, cards []usecase.ArticleCard, err error, want ...string) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, card := range cards {
		got = append(got, card.Slug)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("slugs = %v; want %v", got, want)
	}
}

func integrationPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("WIKI_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set WIKI_TEST_DATABASE_URL to run PostgreSQL integration tests")
	}
	admin, err := pgxpool.New(t.Context(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)

	schema := fmt.Sprintf("wiki_test_%d", time.Now().UnixNano())
	identifier := pgx.Identifier{schema}.Sanitize()
	if _, err := admin.Exec(t.Context(), "CREATE SCHEMA "+identifier); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := admin.Exec(ctx, "DROP SCHEMA "+identifier+" CASCADE"); err != nil {
			t.Errorf("clean up test schema: %v", err)
		}
	})

	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	config.ConnConfig.RuntimeParams["search_path"] = identifier
	pool, err := pgxpool.NewWithConfig(t.Context(), config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func applySQL(t *testing.T, pool *pgxpool.Pool, path ...string) {
	t.Helper()
	filename := filepath.Join(append([]string{"..", "..", "db"}, path...)...)
	sql, err := os.ReadFile(filename)
	if err != nil {
		t.Fatal(err)
	}
	err = pgx.BeginFunc(t.Context(), pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), string(sql))
		return err
	})
	if err != nil {
		t.Fatalf("apply %s: %v", filename, err)
	}
}
