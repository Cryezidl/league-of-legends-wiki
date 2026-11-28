package usecase

import (
	"context"
	"errors"
	"testing"

	"runeterra-wiki/internal/domain"
)

func TestPublicArticleOnlyUsesPublishedProjection(t *testing.T) {
	reader := &publicReaderStub{
		page: ArticlePage{Article: ArticleCard{Slug: "demacia", Kind: domain.KindRegion}},
	}
	service := NewPublic(reader)
	page, err := service.Article(t.Context(), " demacia ")
	if err != nil || page.Article.Slug != "demacia" {
		t.Fatalf("published article = %+v, error = %v", page, err)
	}
	if _, err := service.Article(t.Context(), "unpublished-draft"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unpublished article error = %v", err)
	}
}

func TestPublicSearchNormalizesFilter(t *testing.T) {
	reader := &publicReaderStub{}
	service := NewPublic(reader)
	_, err := service.Search(t.Context(), ArticleFilter{
		Query: " Люкс ", Kind: domain.KindCharacter, RegionSlug: " demacia ",
	})
	if err != nil {
		t.Fatal(err)
	}
	want := ArticleFilter{
		Query: "Люкс", Kind: domain.KindCharacter, RegionSlug: "demacia", Page: Page{Limit: 20},
	}
	if reader.filter != want {
		t.Fatalf("search filter = %+v; want %+v", reader.filter, want)
	}
}

type publicReaderStub struct {
	PublishedReader
	page   ArticlePage
	filter ArticleFilter
}

func (r *publicReaderStub) PublishedArticle(_ context.Context, slug string) (ArticlePage, error) {
	if slug != r.page.Article.Slug {
		return ArticlePage{}, ErrNotFound
	}
	return r.page, nil
}

func (r *publicReaderStub) SearchPublished(_ context.Context, filter ArticleFilter) ([]ArticleCard, error) {
	r.filter = filter
	return nil, nil
}
