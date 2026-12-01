package usecase

import (
	"fmt"
	"math"
	"strings"

	"runeterra-wiki/internal/domain"
)

// DraftLink relates the article being edited to another article. A character
// owns its links to regions and other characters. Regions own their curated
// character links. Events own their links to regions, locations and
// participants. Public views represent participation as a
// character-to-event edge.
type DraftLink struct {
	TargetID    domain.ArticleID    `json:"target_id"`
	Kind        domain.RelationKind `json:"kind"`
	Label       string              `json:"label"`
	TargetTitle string              `json:"target_title,omitempty"`
}

type DraftMedia struct {
	MediaID  domain.MediaID `json:"media_id"`
	Caption  string         `json:"caption"`
	Position int            `json:"position"`
}

type EventTiming struct {
	TimeLabel string `json:"time_label"`
	Order     *int   `json:"order"`
}

type MarkerPosition struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

type DraftInput struct {
	Kind            domain.ArticleKind
	Slug            string
	Title           string
	Body            string
	RegionID        *domain.ArticleID
	Links           []DraftLink
	Media           []DraftMedia
	Event           *EventTiming
	Marker          *MarkerPosition
	Profile         *domain.CharacterProfile
	RegionDetails   *domain.RegionDetails
	ItemDetails     *domain.ItemDetails
	EventReferences []domain.EventReference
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
	if details := input.RegionDetails; details != nil {
		if article.Kind != domain.KindRegion || (details.SymbolID != nil && *details.SymbolID <= 0) {
			return ManagedArticle{}, fmt.Errorf("%w: invalid region details", ErrInvalidInput)
		}
		normalized := *details
		normalized.RepresentativeNames, err = normalizeRegionNames(details.RepresentativeNames)
		if err != nil {
			return ManagedArticle{}, err
		}
		normalized.ConnectionNames, err = normalizeRegionNames(details.ConnectionNames)
		if err != nil {
			return ManagedArticle{}, err
		}
		input.RegionDetails = &normalized
	}
	if input.ItemDetails != nil && article.Kind != domain.KindItem {
		return ManagedArticle{}, fmt.Errorf("%w: item details require an item", ErrInvalidInput)
	}
	references, err := normalizeEventReferences(article.Kind, input.EventReferences)
	if err != nil {
		return ManagedArticle{}, err
	}

	return ManagedArticle{
		Article:         article,
		Links:           input.Links,
		Media:           input.Media,
		Event:           input.Event,
		Marker:          input.Marker,
		Profile:         input.Profile,
		RegionDetails:   input.RegionDetails,
		ItemDetails:     input.ItemDetails,
		EventReferences: references,
	}, nil
}

func normalizeEventReferences(kind domain.ArticleKind, references []domain.EventReference) ([]domain.EventReference, error) {
	if len(references) == 0 {
		return nil, nil
	}
	if kind != domain.KindEvent {
		return nil, fmt.Errorf("%w: event references require an event", ErrInvalidInput)
	}
	type referenceKey struct {
		kind domain.RelationKind
		name string
	}
	seen := make(map[referenceKey]bool, len(references))
	normalized := make([]domain.EventReference, 0, len(references))
	for _, entry := range references {
		entry.Name = strings.TrimSpace(entry.Name)
		entry.Description = strings.TrimSpace(entry.Description)
		key := referenceKey{entry.Kind, strings.ToLower(entry.Name)}
		if entry.Name == "" || seen[key] {
			return nil, fmt.Errorf("%w: event references need distinct names per group", ErrInvalidInput)
		}
		switch entry.Kind {
		case domain.RelationEventParticipation:
		case domain.RelationEventRegion, domain.RelationEventLocation:
			if entry.Description != "" {
				return nil, fmt.Errorf("%w: a description requires a participant", ErrInvalidInput)
			}
		default:
			return nil, fmt.Errorf("%w: invalid event reference kind", ErrInvalidInput)
		}
		seen[key] = true
		normalized = append(normalized, entry)
	}
	return normalized, nil
}

func normalizeRegionNames(names []string) ([]string, error) {
	var result []string
	seen := make(map[string]bool, len(names))
	for _, name := range names {
		name = strings.TrimSpace(name)
		key := strings.ToLower(name)
		if name == "" || seen[key] {
			return nil, fmt.Errorf("%w: region references need distinct names", ErrInvalidInput)
		}
		seen[key] = true
		result = append(result, name)
	}
	return result, nil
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
		case domain.RelationEventParticipation, domain.RelationEventLocation, domain.RelationEventRegion:
			ownerKind = domain.KindEvent
		case domain.RelationRegionRepresentative, domain.RelationRegionRelatedCharacter, domain.RelationRegionConnection:
			ownerKind = domain.KindRegion
		}
		if ownerKind != article.Kind || link.TargetID <= 0 || link.TargetID == article.ID {
			return fmt.Errorf("%w: invalid article link", ErrInvalidInput)
		}
		kind := link.Kind
		if kind == domain.RelationRegionRelatedCharacter {
			kind = domain.RelationRegionConnection
		}
		key := linkKey{target: link.TargetID, kind: kind}
		if _, exists := seen[key]; exists {
			return fmt.Errorf("%w: duplicate article link", ErrInvalidInput)
		}
		seen[key] = struct{}{}
	}
	if article.Kind == domain.KindRegion {
		for _, link := range links {
			if link.Kind == domain.RelationRegionRepresentative {
				if _, exists := seen[linkKey{target: link.TargetID, kind: domain.RelationRegionConnection}]; exists {
					return fmt.Errorf("%w: a region character cannot be listed in both groups", ErrInvalidInput)
				}
			}
		}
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
