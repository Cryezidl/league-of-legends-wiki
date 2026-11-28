package domain

import "errors"

type RelationKind string

const (
	// RelationCharacterRegion connects a character to a region.
	RelationCharacterRegion RelationKind = "character_region"
	// RelationCharacterRelationship connects one character to another.
	RelationCharacterRelationship RelationKind = "character_relationship"
	// RelationEventParticipation connects a character to an event.
	RelationEventParticipation RelationKind = "event_participation"
	// RelationEventLocation connects an event to a location.
	RelationEventLocation RelationKind = "event_location"
	// RelationLocationRegion and RelationEventRegion describe derived links in public views.
	RelationLocationRegion RelationKind = "location_region"
	RelationEventRegion    RelationKind = "event_region"
)

type ArticleRelation struct {
	FromArticleID ArticleID
	ToArticleID   ArticleID
	Kind          RelationKind
	Label         string
}

type EventDetails struct {
	ArticleID ArticleID
	TimeLabel string
	// TimelineOrder is nil when the event's place in the chronology is unknown.
	TimelineOrder *int
}

var ErrInvalidMapCoordinates = errors.New("map coordinates must be between 0 and 1")

type MapMarker struct {
	ArticleID ArticleID
	X         float64
	Y         float64
}

func (m MapMarker) ValidateCoordinates() error {
	if !(m.X >= 0 && m.X <= 1 && m.Y >= 0 && m.Y <= 1) {
		return ErrInvalidMapCoordinates
	}
	return nil
}

type MediaID int64

type MediaKind string

const (
	MediaImage   MediaKind = "image"
	MediaYouTube MediaKind = "youtube"
)

type MediaAsset struct {
	ID        MediaID
	Kind      MediaKind
	Title     string
	SourceURL string

	StorageKey     string
	YouTubeVideoID string
}

type ArticleMedia struct {
	ArticleID ArticleID
	MediaID   MediaID
	Caption   string
	Position  int
}
