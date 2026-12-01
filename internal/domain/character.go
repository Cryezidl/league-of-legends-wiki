package domain

// CharacterProfile contains optional lore and reading links for a character.
// The region is represented by the character's existing article relations.
type CharacterProfile struct {
	FullName   string              `json:"full_name,omitempty"`
	Aliases    string              `json:"aliases,omitempty"`
	Titles     string              `json:"titles,omitempty"`
	Species    string              `json:"species,omitempty"`
	Pronouns   string              `json:"pronouns,omitempty"`
	Age        string              `json:"age,omitempty"`
	Equipment  string              `json:"equipment,omitempty"`
	Status     string              `json:"status,omitempty"`
	Origin     string              `json:"origin,omitempty"`
	Residence  string              `json:"residence,omitempty"`
	Family     string              `json:"family,omitempty"`
	Occupation string              `json:"occupation,omitempty"`
	Traits     string              `json:"traits,omitempty"`
	Abilities  []CharacterAbility  `json:"abilities,omitempty"`
	Resources  []CharacterResource `json:"resources,omitempty"`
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
