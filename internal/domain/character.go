package domain

// CharacterProfile contains optional lore and reading links for a character.
// Region entries describe the character's specific ties to regions. General
// region membership remains an article relation.
type CharacterProfile struct {
	Summary     *string               `json:"summary,omitempty"`
	FullName    string                `json:"full_name,omitempty"`
	Titles      string                `json:"titles,omitempty"`
	Species     string                `json:"species,omitempty"`
	Age         string                `json:"age,omitempty"`
	Traits      string                `json:"traits,omitempty"`
	Abilities   []CharacterAbility    `json:"abilities,omitempty"`
	Resources   []CharacterResource   `json:"resources,omitempty"`
	Nicknames   []CharacterNickname   `json:"nicknames,omitempty"`
	Connections []CharacterConnection `json:"connections,omitempty"`
	Biography   []BiographyStage      `json:"biography"`
	Statuses    []string              `json:"statuses,omitempty"`
	Occupations []string              `json:"occupations,omitempty"`
	Regions     []CharacterRegion     `json:"regions,omitempty"`
}

type BiographyStage struct {
	Title     string   `json:"title"`
	Body      string   `json:"body"`
	EventSlug string   `json:"event_slug,omitempty"`
	ImageID   *MediaID `json:"image_id,omitempty"`
}

type CharacterRegion struct {
	ProfileReference
	Label string `json:"label,omitempty"`
}

// ProfileReference can be displayed as plain text until a matching article exists.
type ProfileReference struct {
	Name string `json:"name"`
	Slug string `json:"slug,omitempty"`
}

type CharacterNickname struct {
	Name  string            `json:"name"`
	Giver *ProfileReference `json:"giver,omitempty"`
}

type CharacterConnection struct {
	ProfileReference
	Label string `json:"label"`
}

type CharacterAbility struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	ImageID     *MediaID `json:"image_id,omitempty"`
}

type CharacterResource struct {
	Kind        CharacterResourceKind `json:"kind"`
	Title       string                `json:"title"`
	URL         string                `json:"url"`
	Description string                `json:"description,omitempty"`
}

type CharacterResourceKind string

const (
	ResourceComic     CharacterResourceKind = "comic"
	ResourceBiography CharacterResourceKind = "biography"
	ResourceStory     CharacterResourceKind = "story"
)
