package usecase

import (
	"context"
	"errors"
	"strings"

	"runeterra-wiki/internal/domain"
)

var (
	ErrNotFound     = errors.New("resource not found")
	ErrInvalidInput = errors.New("invalid input")
)

type Page struct {
	Limit  int
	Offset int
}

func (p Page) normalized() (Page, error) {
	if p.Limit < 0 || p.Limit > 100 || p.Offset < 0 {
		return Page{}, ErrInvalidInput
	}
	if p.Limit == 0 {
		p.Limit = 20
	}
	return p, nil
}

type ArticleFilter struct {
	Query      string
	Kind       domain.ArticleKind
	RegionSlug string
	Page       Page
}

type TimelineFilter struct {
	RegionSlug    string
	CharacterSlug string
	Page          Page
}

type ArticleCard struct {
	Slug       string
	Title      string
	Kind       domain.ArticleKind
	CoverImage domain.MediaID
}

type RelatedArticle struct {
	Article  ArticleCard
	Kind     domain.RelationKind
	Label    string
	Incoming bool
}

type MediaItem struct {
	Asset    domain.MediaAsset
	Caption  string
	Position int
}

type ArticlePage struct {
	Article         ArticleCard
	Body            string
	Region          *ArticleCard
	Related         []RelatedArticle
	Media           []MediaItem
	Profile         *domain.CharacterProfile
	RegionDetails   *domain.RegionDetails
	ItemDetails     *domain.ItemDetails
	EventReferences []domain.EventReference
}

type TimelineEntry struct {
	Article   ArticleCard
	TimeLabel string
	Order     *int
}

type MapPoint struct {
	Article ArticleCard
	X       float64
	Y       float64
}

// PublishedReader filters visibility before pagination, including regional and
// related cards and any articles used to match region or character filters.
type PublishedReader interface {
	SearchPublished(ctx context.Context, filter ArticleFilter) ([]ArticleCard, error)
	// PublishedArticle returns ErrNotFound for missing and unpublished articles.
	PublishedArticle(ctx context.Context, slug string) (ArticlePage, error)
	// PublishedTimeline returns events in chronological order, unknown order last.
	PublishedTimeline(ctx context.Context, filter TimelineFilter) ([]TimelineEntry, error)
	PublishedMapPoints(ctx context.Context, regionSlug string) ([]MapPoint, error)
	// PublishedImageKey returns a key only for an image attached to a published article.
	PublishedImageKey(ctx context.Context, id domain.MediaID) (string, error)
}

type Public struct {
	reader PublishedReader
}

func NewPublic(reader PublishedReader) Public {
	return Public{reader: reader}
}

func (s Public) Search(ctx context.Context, filter ArticleFilter) ([]ArticleCard, error) {
	if filter.Kind != "" && !filter.Kind.Valid() {
		return nil, domain.ErrInvalidArticleKind
	}
	page, err := filter.Page.normalized()
	if err != nil {
		return nil, err
	}
	filter.Query = strings.TrimSpace(filter.Query)
	filter.RegionSlug = strings.TrimSpace(filter.RegionSlug)
	filter.Page = page
	return s.reader.SearchPublished(ctx, filter)
}

func (s Public) Article(ctx context.Context, slug string) (ArticlePage, error) {
	slug = strings.TrimSpace(slug)
	if slug == "" {
		return ArticlePage{}, ErrInvalidInput
	}
	return s.reader.PublishedArticle(ctx, slug)
}

func (s Public) Timeline(ctx context.Context, filter TimelineFilter) ([]TimelineEntry, error) {
	page, err := filter.Page.normalized()
	if err != nil {
		return nil, err
	}
	filter.RegionSlug = strings.TrimSpace(filter.RegionSlug)
	filter.CharacterSlug = strings.TrimSpace(filter.CharacterSlug)
	filter.Page = page
	return s.reader.PublishedTimeline(ctx, filter)
}

func (s Public) MapPoints(ctx context.Context, regionSlug string) ([]MapPoint, error) {
	return s.reader.PublishedMapPoints(ctx, strings.TrimSpace(regionSlug))
}

func (s Public) ImageKey(ctx context.Context, id domain.MediaID) (string, error) {
	if id <= 0 {
		return "", ErrInvalidInput
	}
	return s.reader.PublishedImageKey(ctx, id)
}
