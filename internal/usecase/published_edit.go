package usecase

import (
	"bytes"
	"context"
	"encoding/json"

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
	default:
		return ErrInvalidInput
	}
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
