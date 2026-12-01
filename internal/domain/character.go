package domain

// CharacterProfile contains optional lore and reading links for a character.
// BirthRegion and CurrentRegion describe specific ties to regions. General
// region membership remains an article relation.
type CharacterProfile struct {
	FullName      string                `json:"full_name,omitempty"`
	Aliases       string                `json:"aliases,omitempty"`
	Titles        string                `json:"titles,omitempty"`
	Species       string                `json:"species,omitempty"`
	Age           string                `json:"age,omitempty"`
	Equipment     string                `json:"equipment,omitempty"`
	Status        string                `json:"status,omitempty"`
	Origin        string                `json:"origin,omitempty"`
	Residence     string                `json:"residence,omitempty"`
	Family        string                `json:"family,omitempty"`
	Occupation    string                `json:"occupation,omitempty"`
	Traits        string                `json:"traits,omitempty"`
	Abilities     []CharacterAbility    `json:"abilities,omitempty"`
	Resources     []CharacterResource   `json:"resources,omitempty"`
	Partner       string                `json:"partner,omitempty"`
	Faction       string                `json:"faction,omitempty"`
	OtherNames    string                `json:"other_names,omitempty"`
	BirthRegion   *ProfileReference     `json:"birth_region,omitempty"`
	CurrentRegion *ProfileReference     `json:"current_region,omitempty"`
	Nicknames     []CharacterNickname   `json:"nicknames,omitempty"`
	Connections   []CharacterConnection `json:"connections,omitempty"`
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
	Name        string `json:"name"`
	Description string `json:"description"`
}

type CharacterResource struct {
	Kind  CharacterResourceKind `json:"kind"`
	Title string                `json:"title"`
	URL   string                `json:"url"`
}

type CharacterResourceKind string

const (
	ResourceComic     CharacterResourceKind = "comic"
	ResourceBiography CharacterResourceKind = "biography"
	ResourceStory     CharacterResourceKind = "story"
)
