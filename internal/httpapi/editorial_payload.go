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

type draftLink struct {
	TargetID domain.ArticleID    `json:"target_id"`
	Kind     domain.RelationKind `json:"kind"`
	Label    string              `json:"label"`
}

type draftMedia struct {
	MediaID  domain.MediaID `json:"media_id"`
	Caption  string         `json:"caption"`
	Position int            `json:"position"`
}

type draftEvent struct {
	TimeLabel string `json:"time_label"`
	Order     *int   `json:"order"`
}

type draftMarker struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

type draftBody struct {
	articleCard
	Body     string                   `json:"body"`
	RegionID *domain.ArticleID        `json:"region_id"`
	Links    []draftLink              `json:"links"`
	Media    []draftMedia             `json:"media"`
	Event    *draftEvent              `json:"event"`
	Marker   *draftMarker             `json:"marker"`
	Profile  *domain.CharacterProfile `json:"profile,omitempty"`
}

type managedArticle struct {
	draftBody
	ID         domain.ArticleID     `json:"id"`
	Revision   int64                `json:"revision"`
	Status     domain.ArticleStatus `json:"status"`
	ReviewNote string               `json:"review_note"`
}

func (draft draftBody) input() usecase.DraftInput {
	input := usecase.DraftInput{
		Kind: draft.Kind, Slug: draft.Slug, Title: draft.Title, Body: draft.Body, RegionID: draft.RegionID,
		Profile: draft.Profile,
	}
	for _, link := range draft.Links {
		input.Links = append(input.Links, usecase.DraftLink(link))
	}
	for _, item := range draft.Media {
		input.Media = append(input.Media, usecase.DraftMedia(item))
	}
	if draft.Event != nil {
		event := usecase.EventTiming(*draft.Event)
		input.Event = &event
	}
	if draft.Marker != nil {
		marker := usecase.MarkerPosition(*draft.Marker)
		input.Marker = &marker
	}
	return input
}

func managedArticleResponse(item usecase.ManagedArticle) managedArticle {
	a := item.Article
	result := managedArticle{
		ID: a.ID, Revision: item.Revision, Status: a.Status, ReviewNote: a.ReviewNote,
		draftBody: draftBody{
			articleCard: articleCard{Slug: a.Slug, Title: a.Title, Kind: a.Kind},
			Body:        a.Body, RegionID: a.RegionID,
			Links: make([]draftLink, 0, len(item.Links)), Media: make([]draftMedia, 0, len(item.Media)),
			Profile: item.Profile,
		},
	}
	for _, link := range item.Links {
		result.Links = append(result.Links, draftLink(link))
	}
	for _, media := range item.Media {
		result.Media = append(result.Media, draftMedia(media))
	}
	if item.Event != nil {
		event := draftEvent(*item.Event)
		result.Event = &event
	}
	if item.Marker != nil {
		marker := draftMarker(*item.Marker)
		result.Marker = &marker
	}
	return result
}
