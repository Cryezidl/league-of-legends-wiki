package domain

import (
	"errors"
	"strings"
)

type ArticleID int64

type ArticleKind string

const (
	KindRegion    ArticleKind = "region"
	KindLocation  ArticleKind = "location"
	KindCharacter ArticleKind = "character"
	KindEvent     ArticleKind = "event"
	KindItem      ArticleKind = "item"
)

func (kind ArticleKind) Valid() bool {
	switch kind {
	case KindRegion, KindLocation, KindCharacter, KindEvent, KindItem:
		return true
	default:
		return false
	}
}

type ArticleStatus string

const (
	StatusDraft     ArticleStatus = "draft"
	StatusInReview  ArticleStatus = "in_review"
	StatusPublished ArticleStatus = "published"
)

var (
	ErrInvalidArticleKind = errors.New("invalid article kind")
	ErrArticleIdentity    = errors.New("article title and slug are required")
	ErrInvalidTransition  = errors.New("invalid article status transition")
	ErrReviewNoteRequired = errors.New("a review note is required to return an article")
)

type Article struct {
	ID         ArticleID
	Kind       ArticleKind
	Slug       string
	Title      string
	Body       string
	Status     ArticleStatus
	ReviewNote string

	// RegionID identifies the containing region of a location, if known.
	RegionID *ArticleID
}

func NewArticle(kind ArticleKind, slug, title string) (Article, error) {
	if !kind.Valid() {
		return Article{}, ErrInvalidArticleKind
	}

	slug = strings.TrimSpace(slug)
	title = strings.TrimSpace(title)
	if slug == "" || title == "" {
		return Article{}, ErrArticleIdentity
	}

	return Article{Kind: kind, Slug: slug, Title: title, Status: StatusDraft}, nil
}

func (a *Article) SubmitForReview() error {
	if a.Status != StatusDraft {
		return ErrInvalidTransition
	}
	a.Status = StatusInReview
	a.ReviewNote = ""
	return nil
}

func (a *Article) ReturnToDraft(note string) error {
	if a.Status != StatusInReview {
		return ErrInvalidTransition
	}
	note = strings.TrimSpace(note)
	if note == "" {
		return ErrReviewNoteRequired
	}
	a.Status = StatusDraft
	a.ReviewNote = note
	return nil
}

func (a *Article) Publish() error {
	if a.Status != StatusInReview {
		return ErrInvalidTransition
	}
	a.Status = StatusPublished
	return nil
}
