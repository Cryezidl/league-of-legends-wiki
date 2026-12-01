package httpapi

import (
	"strconv"

	"runeterra-wiki/internal/domain"
	"runeterra-wiki/internal/usecase"
)

type itemList[T any] struct {
	Items []T `json:"items"`
}

type errorResponse struct {
	Error string `json:"error"`
}

type articleCard struct {
	Slug  string             `json:"slug"`
	Title string             `json:"title"`
	Kind  domain.ArticleKind `json:"kind"`
}

type relatedArticle struct {
	Article  articleCard         `json:"article"`
	Kind     domain.RelationKind `json:"kind"`
	Label    string              `json:"label"`
	Incoming bool                `json:"incoming"`
}

type mediaItem struct {
	Kind           domain.MediaKind `json:"kind"`
	Title          string           `json:"title"`
	SourceURL      string           `json:"source_url"`
	Caption        string           `json:"caption"`
	Position       int              `json:"position"`
	ImageURL       string           `json:"image_url,omitempty"`
	YouTubeVideoID string           `json:"youtube_video_id,omitempty"`
}

type articlePage struct {
	Article articleCard              `json:"article"`
	Body    string                   `json:"body"`
	Region  *articleCard             `json:"region"`
	Related []relatedArticle         `json:"related"`
	Media   []mediaItem              `json:"media"`
	Profile *domain.CharacterProfile `json:"profile,omitempty"`
}

type timelineEntry struct {
	Article   articleCard `json:"article"`
	TimeLabel string      `json:"time_label"`
	Order     *int        `json:"order"`
}

type mapPoint struct {
	Article articleCard `json:"article"`
	X       float64     `json:"x"`
	Y       float64     `json:"y"`
}

func articleResponse(page usecase.ArticlePage) articlePage {
	result := articlePage{
		Article: articleCard(page.Article),
		Body:    page.Body,
		Related: make([]relatedArticle, 0, len(page.Related)),
		Media:   make([]mediaItem, 0, len(page.Media)),
		Profile: page.Profile,
	}
	if page.Region != nil {
		region := articleCard(*page.Region)
		result.Region = &region
	}
	for _, link := range page.Related {
		result.Related = append(result.Related, relatedArticle{
			Article: articleCard(link.Article), Kind: link.Kind, Label: link.Label, Incoming: link.Incoming,
		})
	}
	for _, item := range page.Media {
		asset := item.Asset
		media := mediaItem{
			Kind: asset.Kind, Title: asset.Title, SourceURL: asset.SourceURL, Caption: item.Caption, Position: item.Position,
		}
		switch asset.Kind {
		case domain.MediaImage:
			media.ImageURL = "/api/media/" + strconv.FormatInt(int64(asset.ID), 10)
		case domain.MediaYouTube:
			media.YouTubeVideoID = asset.YouTubeVideoID
		}
		result.Media = append(result.Media, media)
	}
	return result
}
