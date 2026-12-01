package usecase

import (
	"fmt"
	"net/url"
	"strings"

	"runeterra-wiki/internal/domain"
)

func validateCharacterProfile(kind domain.ArticleKind, profile *domain.CharacterProfile) error {
	if profile == nil {
		return nil
	}
	if kind != domain.KindCharacter {
		return fmt.Errorf("%w: a profile requires a character article", ErrInvalidInput)
	}
	for _, reference := range []*domain.ProfileReference{profile.BirthRegion, profile.CurrentRegion} {
		if reference != nil && strings.TrimSpace(reference.Name) == "" {
			return fmt.Errorf("%w: a region needs a name", ErrInvalidInput)
		}
	}
	for _, nickname := range profile.Nicknames {
		if strings.TrimSpace(nickname.Name) == "" ||
			(nickname.Giver != nil && strings.TrimSpace(nickname.Giver.Name) == "") {
			return fmt.Errorf("%w: a nickname and its giver need names", ErrInvalidInput)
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
