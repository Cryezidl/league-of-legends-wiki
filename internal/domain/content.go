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
	RelationEventLocation          RelationKind = "event_location"
	RelationRegionRepresentative   RelationKind = "region_representative"
	RelationRegionRelatedCharacter RelationKind = "region_related_character"
	RelationRegionConnection       RelationKind = "region_connection"
	// RelationEventRegion can be explicit or derived from the location of the event.
	RelationEventRegion RelationKind = "event_region"
	// RelationLocationRegion describes a derived link in public views.
	RelationLocationRegion RelationKind = "location_region"
)

type EventReference struct {
	Kind        RelationKind `json:"kind"`
	Name        string       `json:"name"`
	Description string       `json:"description,omitempty"`
}

type RegionDetails struct {
	SymbolID            *MediaID `json:"symbol_id,omitempty"`
	Summary             *string  `json:"summary,omitempty"`
	History             string   `json:"history,omitempty"`
	Geography           string   `json:"geography,omitempty"`
	Culture             string   `json:"culture,omitempty"`
	RepresentativeNames []string `json:"representative_names,omitempty"`
	ConnectionNames     []string `json:"connection_names,omitempty"`
}

type ItemDetails struct {
	Type   string `json:"type,omitempty"`
	Origin string `json:"origin,omitempty"`
}

var ErrInvalidMapCoordinates = errors.New("map coordinates must be between 0 and 1")

type MapMarker struct {
	X float64
	Y float64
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
	MediaModel   MediaKind = "model"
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
