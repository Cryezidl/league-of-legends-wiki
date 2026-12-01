package usecase

import (
	"errors"
	"fmt"
	"net/url"
	"strings"

	"runeterra-wiki/internal/domain"
)

var ErrBiographyEvent = errors.New("biography event must be a published event article")

func validateCharacterProfile(kind domain.ArticleKind, profile *domain.CharacterProfile) error {
	if profile == nil {
		return nil
	}
	if kind != domain.KindCharacter {
		return fmt.Errorf("%w: a profile requires a character article", ErrInvalidInput)
	}
	for _, list := range [][]string{profile.Statuses, profile.Occupations} {
		for _, value := range list {
			if strings.TrimSpace(value) == "" {
				return fmt.Errorf("%w: a status or occupation cannot be empty", ErrInvalidInput)
			}
		}
	}
	for _, region := range profile.Regions {
		if strings.TrimSpace(region.Name) == "" {
			return fmt.Errorf("%w: a region needs a name", ErrInvalidInput)
		}
	}
	for _, stage := range profile.Biography {
		if strings.TrimSpace(stage.Title) == "" || strings.TrimSpace(stage.Body) == "" {
			return fmt.Errorf("%w: a biography stage needs a title and description", ErrInvalidInput)
		}
		if strings.TrimSpace(stage.EventSlug) != stage.EventSlug {
			return ErrBiographyEvent
		}
	}
	for _, name := range profile.Nicknames {
		if strings.TrimSpace(name.Name) == "" ||
			(name.Giver != nil && strings.TrimSpace(name.Giver.Name) == "") {
			return fmt.Errorf("%w: an alternate name and its giver need names", ErrInvalidInput)
		}
	}
	for _, connection := range profile.Connections {
		if strings.TrimSpace(connection.Name) == "" || strings.TrimSpace(connection.Label) == "" {
			return fmt.Errorf("%w: a character connection needs a name and a description", ErrInvalidInput)
		}
	}
	for _, ability := range profile.Abilities {
		if strings.TrimSpace(ability.Name) == "" || strings.TrimSpace(ability.Description) == "" {
			return fmt.Errorf("%w: an ability requires a name and description", ErrInvalidInput)
		}
	}
	for _, resource := range profile.Resources {
		switch resource.Kind {
		case domain.ResourceComic, domain.ResourceBiography, domain.ResourceStory:
		default:
			return fmt.Errorf("%w: invalid character resource kind", ErrInvalidInput)
		}
		address, err := url.Parse(resource.URL)
		if err != nil || address.Hostname() == "" || address.User != nil ||
			(address.Scheme != "https" && address.Scheme != "http") || strings.TrimSpace(resource.Title) == "" {
			return fmt.Errorf("%w: a resource requires a title and an HTTP(S) URL", ErrInvalidInput)
		}
	}
	return nil
}
