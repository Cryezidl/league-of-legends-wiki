package httpapi

import (
	"runeterra-wiki/internal/domain"
	"runeterra-wiki/internal/usecase"
)

type managedSummary struct {
	articleCard
	ID       domain.ArticleID `json:"id"`
	Revision int64            `json:"revision"`
}

type draftBody struct {
	articleCard
	Body            string                   `json:"body"`
	RegionID        *domain.ArticleID        `json:"region_id"`
	Links           []usecase.DraftLink      `json:"links"`
	Media           []usecase.DraftMedia     `json:"media"`
	Event           *usecase.EventTiming     `json:"event"`
	Marker          *usecase.MarkerPosition  `json:"marker"`
	Profile         *domain.CharacterProfile `json:"profile,omitempty"`
	RegionDetails   *domain.RegionDetails    `json:"region_details,omitempty"`
	ItemDetails     *domain.ItemDetails      `json:"item_details,omitempty"`
	EventReferences []domain.EventReference  `json:"event_references,omitempty"`
}

type managedArticle struct {
	draftBody
	ID         domain.ArticleID     `json:"id"`
	Revision   int64                `json:"revision"`
	Status     domain.ArticleStatus `json:"status"`
	ReviewNote string               `json:"review_note"`
}

func (draft draftBody) input() usecase.DraftInput {
	return usecase.DraftInput{
		Kind: draft.Kind, Slug: draft.Slug, Title: draft.Title, Body: draft.Body, RegionID: draft.RegionID,
		Links: draft.Links, Media: draft.Media, Event: draft.Event, Marker: draft.Marker,
		Profile: draft.Profile, RegionDetails: draft.RegionDetails, ItemDetails: draft.ItemDetails,
		EventReferences: draft.EventReferences,
	}
}

func managedArticleResponse(item usecase.ManagedArticle) managedArticle {
	a := item.Article
	return managedArticle{
		ID: a.ID, Revision: item.Revision, Status: a.Status, ReviewNote: a.ReviewNote,
		draftBody: draftBody{
			articleCard: articleCard{Slug: a.Slug, Title: a.Title, Kind: a.Kind},
			Body:        a.Body, RegionID: a.RegionID,
			Links: append([]usecase.DraftLink{}, item.Links...), Media: append([]usecase.DraftMedia{}, item.Media...),
			Event: item.Event, Marker: item.Marker, Profile: item.Profile,
			RegionDetails: item.RegionDetails, ItemDetails: item.ItemDetails,
			EventReferences: item.EventReferences,
		},
	}
}
