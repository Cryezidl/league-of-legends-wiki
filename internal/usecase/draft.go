package usecase

import (
	"fmt"
	"math"

	"runeterra-wiki/internal/domain"
)

// DraftLink relates the article being edited to another article. A character
// owns its links to regions and other characters. An event owns its links to
// locations and participants. Public views represent participation as a
// character-to-event edge.
type DraftLink struct {
	TargetID domain.ArticleID
	Kind     domain.RelationKind
	Label    string
}

type DraftMedia struct {
	MediaID  domain.MediaID
	Caption  string
	Position int
}

type EventTiming struct {
	TimeLabel string
	Order     *int
}

type MarkerPosition struct {
	X float64
	Y float64
}

type DraftInput struct {
	Kind     domain.ArticleKind
	Slug     string
	Title    string
	Body     string
	RegionID *domain.ArticleID
	Links    []DraftLink
	Media    []DraftMedia
	Event    *EventTiming
	Marker   *MarkerPosition
	Profile  *domain.CharacterProfile
}

func (input DraftInput) prepare(id domain.ArticleID) (ManagedArticle, error) {
	article, err := domain.NewArticle(input.Kind, input.Slug, input.Title)
	if err != nil {
		return ManagedArticle{}, err
	}
	article.ID = id
	article.Body = input.Body

	if input.RegionID != nil {
		if article.Kind != domain.KindLocation || *input.RegionID <= 0 || *input.RegionID == id {
			return ManagedArticle{}, fmt.Errorf("%w: a containing region is allowed only for a location", ErrInvalidInput)
		}
		article.RegionID = input.RegionID
	}

	if input.Event != nil {
		if article.Kind != domain.KindEvent {
			return ManagedArticle{}, fmt.Errorf("%w: timing is allowed only for an event", ErrInvalidInput)
		}
		if order := input.Event.Order; order != nil && (*order < math.MinInt32 || *order > math.MaxInt32) {
			return ManagedArticle{}, fmt.Errorf("%w: event order is out of range", ErrInvalidInput)
		}
	}
	if input.Marker != nil {
		if article.Kind != domain.KindRegion && article.Kind != domain.KindLocation {
			return ManagedArticle{}, fmt.Errorf("%w: a marker requires a region or location", ErrInvalidInput)
		}
		marker := domain.MapMarker{X: input.Marker.X, Y: input.Marker.Y}
		if err := marker.ValidateCoordinates(); err != nil {
			return ManagedArticle{}, err
		}
	}

	if err := validateDraftLinks(article, input.Links); err != nil {
		return ManagedArticle{}, err
	}
	if err := validateDraftMedia(input.Media); err != nil {
		return ManagedArticle{}, err
	}
	if err := validateCharacterProfile(article.Kind, input.Profile); err != nil {
		return ManagedArticle{}, err
	}

	return ManagedArticle{
		Article: article,
		Links:   input.Links,
		Media:   input.Media,
		Event:   input.Event,
		Marker:  input.Marker,
		Profile: input.Profile,
	}, nil
}

func validateDraftLinks(article domain.Article, links []DraftLink) error {
	type linkKey struct {
		target domain.ArticleID
		kind   domain.RelationKind
	}
	seen := make(map[linkKey]struct{}, len(links))
	for _, link := range links {
		var ownerKind domain.ArticleKind
		switch link.Kind {
		case domain.RelationCharacterRegion, domain.RelationCharacterRelationship:
			ownerKind = domain.KindCharacter
		case domain.RelationEventParticipation, domain.RelationEventLocation:
			ownerKind = domain.KindEvent
		}
		if ownerKind != article.Kind || link.TargetID <= 0 || link.TargetID == article.ID {
			return fmt.Errorf("%w: invalid article link", ErrInvalidInput)
		}
		key := linkKey{target: link.TargetID, kind: link.Kind}
		if _, exists := seen[key]; exists {
			return fmt.Errorf("%w: duplicate article link", ErrInvalidInput)
		}
		seen[key] = struct{}{}
	}
	return nil
}

func validateDraftMedia(media []DraftMedia) error {
	seen := make(map[domain.MediaID]struct{}, len(media))
	for _, item := range media {
		if item.MediaID <= 0 || item.Position < 0 || item.Position > math.MaxInt32 {
			return fmt.Errorf("%w: invalid media attachment", ErrInvalidInput)
		}
		if _, exists := seen[item.MediaID]; exists {
			return fmt.Errorf("%w: duplicate media attachment", ErrInvalidInput)
		}
		seen[item.MediaID] = struct{}{}
	}
	return nil
}
