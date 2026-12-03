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

type articleSearchCard struct {
	articleCard
	ImageURL string `json:"image_url,omitempty"`
}

func cardResponse(card usecase.ArticleCard) articleCard {
	return articleCard{Slug: card.Slug, Title: card.Title, Kind: card.Kind}
}

func imageCardResponse(card usecase.ArticleCard) articleSearchCard {
	result := articleSearchCard{articleCard: cardResponse(card)}
	if card.CoverImage > 0 {
		result.ImageURL = mediaFileURL(card.CoverImage)
	}
	return result
}

func mediaFileURL(id domain.MediaID) string {
	return "/api/media/" + strconv.FormatInt(int64(id), 10)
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
	ModelURL       string           `json:"model_url,omitempty"`
	YouTubeVideoID string           `json:"youtube_video_id,omitempty"`
}

type articlePage struct {
	Article       articleCard              `json:"article"`
	Body          string                   `json:"body"`
	Region        *articleCard             `json:"region"`
	Related       []relatedArticle         `json:"related"`
	Media         []mediaItem              `json:"media"`
	Profile       *domain.CharacterProfile `json:"profile,omitempty"`
	RegionDetails *regionPageDetails       `json:"region_details,omitempty"`
	ItemDetails   *domain.ItemDetails      `json:"item_details,omitempty"`
	EventDetails  *eventPageDetails        `json:"event_details,omitempty"`
}

type regionPageDetails struct {
	domain.RegionDetails
	SymbolURL         string              `json:"symbol_url,omitempty"`
	Representatives   []articleSearchCard `json:"representatives"`
	RelatedCharacters []articleSearchCard `json:"related_characters"`
	Connections       []articleSearchCard `json:"connections"`
}

type eventPageDetails struct {
	Regions      []articleCard           `json:"regions"`
	Locations    []articleCard           `json:"locations"`
	Participants []eventParticipant      `json:"participants"`
	References   []domain.EventReference `json:"references,omitempty"`
}

type eventParticipant struct {
	Character   articleSearchCard `json:"character"`
	Description string            `json:"description"`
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
		Article: cardResponse(page.Article),
		Body:    page.Body,
		Related: make([]relatedArticle, 0, len(page.Related)),
		Media:   make([]mediaItem, 0, len(page.Media)),
		Profile: page.Profile,
	}
	if page.Region != nil {
		region := cardResponse(*page.Region)
		result.Region = &region
	}
	switch page.Article.Kind {
	case domain.KindRegion:
		result.RegionDetails = regionDetailsResponse(page)
	case domain.KindItem:
		result.ItemDetails = page.ItemDetails
		if result.ItemDetails == nil {
			result.ItemDetails = &domain.ItemDetails{}
		}
	case domain.KindEvent:
		result.EventDetails = &eventPageDetails{
			Regions: []articleCard{}, Locations: []articleCard{}, Participants: []eventParticipant{}, References: page.EventReferences,
		}
	}
	for _, link := range page.Related {
		result.Related = append(result.Related, relatedArticle{
			Article: cardResponse(link.Article), Kind: link.Kind, Label: link.Label, Incoming: link.Incoming,
		})
		if result.EventDetails != nil {
			switch link.Kind {
			case domain.RelationEventRegion, domain.RelationEventLocation:
				card := cardResponse(link.Article)
				if link.Label != "" {
					card.Title = link.Label
				}
				if link.Kind == domain.RelationEventRegion {
					result.EventDetails.Regions = append(result.EventDetails.Regions, card)
				} else {
					result.EventDetails.Locations = append(result.EventDetails.Locations, card)
				}
			case domain.RelationEventParticipation:
				result.EventDetails.Participants = append(result.EventDetails.Participants, eventParticipant{
					Character: imageCardResponse(link.Article), Description: link.Label,
				})
			}
		}
	}
	for _, item := range page.Media {
		asset := item.Asset
		media := mediaItem{
			Kind: asset.Kind, Title: asset.Title, SourceURL: asset.SourceURL, Caption: item.Caption, Position: item.Position,
		}
		switch asset.Kind {
		case domain.MediaImage:
			media.ImageURL = mediaFileURL(asset.ID)
		case domain.MediaModel:
			media.ModelURL = mediaFileURL(asset.ID)
		case domain.MediaYouTube:
			media.YouTubeVideoID = asset.YouTubeVideoID
		}
		result.Media = append(result.Media, media)
	}
	return result
}

func regionDetailsResponse(page usecase.ArticlePage) *regionPageDetails {
	result := &regionPageDetails{
		Representatives: []articleSearchCard{}, RelatedCharacters: []articleSearchCard{}, Connections: []articleSearchCard{},
	}
	if page.RegionDetails != nil {
		result.RegionDetails = *page.RegionDetails
	}
	if result.Summary == nil {
		result.Summary = &page.Body
	}
	if result.SymbolID != nil {
		result.SymbolURL = mediaFileURL(*result.SymbolID)
	}
	seen := make(map[string]bool)
	representativeNames := make(map[string]string)
	for _, link := range page.Related {
		if link.Kind == domain.RelationRegionRepresentative {
			representativeNames[link.Article.Slug] = link.Label
		}
		if !link.Incoming && (link.Kind == domain.RelationRegionRelatedCharacter || link.Kind == domain.RelationRegionConnection) {
			card := imageCardResponse(link.Article)
			if link.Kind == domain.RelationRegionConnection && link.Label != "" {
				card.Title = link.Label
			}
			result.Connections = append(result.Connections, card)
			if link.Article.Kind == domain.KindCharacter {
				result.RelatedCharacters = append(result.RelatedCharacters, card)
			}
			seen[link.Article.Slug] = true
		}
	}
	for _, link := range page.Related {
		switch link.Kind {
		case domain.RelationCharacterRegion, domain.RelationRegionRepresentative:
			if !seen[link.Article.Slug] {
				card := imageCardResponse(link.Article)
				if name := representativeNames[link.Article.Slug]; name != "" {
					card.Title = name
				}
				result.Representatives = append(result.Representatives, card)
				seen[link.Article.Slug] = true
			}
		}
	}
	return result
}
