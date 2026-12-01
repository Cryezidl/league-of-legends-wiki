package usecase

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"

	"runeterra-wiki/internal/domain"
)

type PublishedEdit struct {
	Revision int64           `json:"revision"`
	Field    string          `json:"field"`
	Value    json.RawMessage `json:"value"`
}

func (s Editorial) PublishedArticle(ctx context.Context, role Role, slug string) (ManagedArticle, error) {
	ref, err := s.Reference(ctx, role, slug)
	if err != nil {
		return ManagedArticle{}, err
	}
	item, err := s.store.Find(ctx, ref.ID)
	if err != nil {
		return ManagedArticle{}, err
	}
	if item.Article.Status != domain.StatusPublished {
		return ManagedArticle{}, ErrNotFound
	}
	return item, nil
}

func (s Editorial) EditPublished(ctx context.Context, role Role, slug string, edit PublishedEdit) (ManagedArticle, error) {
	current, err := s.PublishedArticle(ctx, role, slug)
	if err != nil {
		return ManagedArticle{}, err
	}
	if edit.Revision <= 0 {
		return ManagedArticle{}, ErrInvalidInput
	}
	if current.Revision != edit.Revision {
		return ManagedArticle{}, ErrConflict
	}
	a := current.Article
	input := DraftInput{
		Kind: a.Kind, Slug: a.Slug, Title: a.Title, Body: a.Body, RegionID: a.RegionID,
		Links: current.Links, Media: current.Media, Event: current.Event, Marker: current.Marker, Profile: current.Profile,
		RegionDetails: current.RegionDetails, ItemDetails: current.ItemDetails,
		EventReferences: current.EventReferences,
	}
	if err := edit.apply(&input); err != nil {
		return ManagedArticle{}, err
	}
	updated, err := input.prepare(a.ID)
	if err != nil {
		return ManagedArticle{}, err
	}
	updated.Article.Status = domain.StatusPublished
	updated.Revision = current.Revision
	return s.store.UpdateArticle(ctx, updated, a.Kind)
}

func (edit PublishedEdit) apply(input *DraftInput) error {
	switch edit.Field {
	case "title":
		return setEditText(edit.Value, &input.Title)
	case "body":
		return setEditText(edit.Value, &input.Body)
	case "region_id":
		if input.Kind != domain.KindLocation {
			return ErrInvalidInput
		}
		return replaceEditValue(edit.Value, &input.RegionID)
	case "event":
		if input.Kind != domain.KindEvent {
			return ErrInvalidInput
		}
		return replaceEditValue(edit.Value, &input.Event)
	case "event_links":
		if input.Kind != domain.KindEvent {
			return ErrInvalidInput
		}
		var change struct {
			Links      *[]DraftLink             `json:"links"`
			References *[]domain.EventReference `json:"event_references"`
		}
		if err := decodeEditValue(edit.Value, &change); err != nil || change.Links == nil || change.References == nil {
			return ErrInvalidInput
		}
		input.Links, input.EventReferences = *change.Links, *change.References
		return nil
	case "marker":
		if input.Kind != domain.KindRegion && input.Kind != domain.KindLocation {
			return ErrInvalidInput
		}
		return replaceEditValue(edit.Value, &input.Marker)
	case "links":
		if input.Kind != domain.KindCharacter && input.Kind != domain.KindEvent && input.Kind != domain.KindRegion {
			return ErrInvalidInput
		}
		return replaceEditValue(edit.Value, &input.Links)
	case "region_details":
		if input.Kind != domain.KindRegion {
			return ErrInvalidInput
		}
		return replaceEditValue(edit.Value, &input.RegionDetails)
	case "region_links":
		if input.Kind != domain.KindRegion {
			return ErrInvalidInput
		}
		var change struct {
			Links               *[]DraftLink `json:"links"`
			RepresentativeNames *[]string    `json:"representative_names"`
			ConnectionNames     *[]string    `json:"connection_names"`
		}
		if err := decodeEditValue(edit.Value, &change); err != nil || change.Links == nil ||
			change.RepresentativeNames == nil || change.ConnectionNames == nil {
			return ErrInvalidInput
		}
		var details domain.RegionDetails
		if input.RegionDetails != nil {
			details = *input.RegionDetails
		}
		details.RepresentativeNames, details.ConnectionNames = *change.RepresentativeNames, *change.ConnectionNames
		input.RegionDetails, input.Links = &details, *change.Links
		return nil
	case "item_details":
		if input.Kind != domain.KindItem {
			return ErrInvalidInput
		}
		return replaceEditValue(edit.Value, &input.ItemDetails)
	case "media":
		return replaceEditValue(edit.Value, &input.Media)
	case "character_regions", "character_connections", "character_media":
		if input.Kind != domain.KindCharacter {
			return ErrInvalidInput
		}
		return edit.applyCharacterGroup(input)
	default:
		field, ok := strings.CutPrefix(edit.Field, "profile.")
		if !ok || field == "" || field != strings.ToLower(field) || input.Kind != domain.KindCharacter || len(edit.Value) == 0 {
			return ErrInvalidInput
		}
		return patchCharacterField(input, field, edit.Value)
	}
}

func (edit PublishedEdit) applyCharacterGroup(input *DraftInput) error {
	var profile domain.CharacterProfile
	if input.Profile != nil {
		profile = *input.Profile
	}
	switch edit.Field {
	case "character_regions":
		var change struct {
			Links   *[]DraftLink              `json:"links"`
			Regions *[]domain.CharacterRegion `json:"regions"`
		}
		if err := decodeEditValue(edit.Value, &change); err != nil || change.Links == nil || change.Regions == nil {
			return ErrInvalidInput
		}
		if err := replaceCharacterLinks(input, domain.RelationCharacterRegion, *change.Links); err != nil {
			return err
		}
		profile.Regions = *change.Regions
	case "character_connections":
		var change struct {
			Connections *[]domain.CharacterConnection `json:"connections"`
			Links       *[]DraftLink                  `json:"links"`
		}
		if err := decodeEditValue(edit.Value, &change); err != nil || change.Connections == nil || change.Links == nil {
			return ErrInvalidInput
		}
		if err := replaceCharacterLinks(input, domain.RelationCharacterRelationship, *change.Links); err != nil {
			return err
		}
		profile.Connections = *change.Connections
	case "character_media":
		var change struct {
			Media     *[]DraftMedia               `json:"media"`
			Resources *[]domain.CharacterResource `json:"resources"`
		}
		if err := decodeEditValue(edit.Value, &change); err != nil || change.Media == nil || change.Resources == nil {
			return ErrInvalidInput
		}
		input.Media, profile.Resources = *change.Media, *change.Resources
	}
	input.Profile = &profile
	return nil
}

func replaceCharacterLinks(input *DraftInput, kind domain.RelationKind, replacement []DraftLink) error {
	for _, link := range replacement {
		if link.Kind != kind {
			return ErrInvalidInput
		}
	}
	links := make([]DraftLink, 0, len(input.Links)+len(replacement))
	for _, link := range input.Links {
		if link.Kind != kind {
			links = append(links, link)
		}
	}
	input.Links = append(links, replacement...)
	return nil
}

func setEditText(value []byte, target *string) error {
	var text *string
	if err := decodeEditValue(value, &text); err != nil || text == nil {
		return ErrInvalidInput
	}
	*target = *text
	return nil
}

func replaceEditValue[T any](value []byte, target *T) error {
	var replacement T
	if err := decodeEditValue(value, &replacement); err != nil {
		return err
	}
	*target = replacement
	return nil
}

func decodeEditValue(value []byte, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(value))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return ErrInvalidInput
	}
	return nil
}

func patchCharacterField(input *DraftInput, field string, value json.RawMessage) error {
	// Merge one key so an edit can't erase unrelated facts or resources.
	values := make(map[string]json.RawMessage)
	if input.Profile != nil {
		existing, err := json.Marshal(input.Profile)
		if err != nil {
			return err
		}
		if err := json.Unmarshal(existing, &values); err != nil {
			return err
		}
	}
	values[field] = value
	merged, err := json.Marshal(values)
	if err != nil {
		return ErrInvalidInput
	}
	var profile domain.CharacterProfile
	if err := decodeEditValue(merged, &profile); err != nil {
		return err
	}
	input.Profile = &profile
	return nil
}
