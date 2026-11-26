package domain

import (
	"errors"
	"testing"
)

func TestArticleReviewWorkflow(t *testing.T) {
	article, err := NewArticle(KindLocation, "demacian-capital", "Столица Демасии")
	if err != nil || article.Status != StatusDraft {
		t.Fatalf("new article status = %q, error = %v; want draft", article.Status, err)
	}

	if err := article.SubmitForReview(); err != nil || article.Status != StatusInReview {
		t.Fatalf("submitted article status = %q, error = %v; want in_review", article.Status, err)
	}

	if err := article.ReturnToDraft("Уточнить источник иллюстрации"); err != nil {
		t.Fatal(err)
	}
	if article.Status != StatusDraft || article.ReviewNote != "Уточнить источник иллюстрации" {
		t.Fatalf("returned article status = %q, note = %q", article.Status, article.ReviewNote)
	}

	if err := article.SubmitForReview(); err != nil {
		t.Fatal(err)
	}
	if article.ReviewNote != "" {
		t.Fatalf("resubmitted article retained review note %q", article.ReviewNote)
	}
	if err := article.Publish(); err != nil || article.Status != StatusPublished {
		t.Fatalf("published article status = %q, error = %v; want published", article.Status, err)
	}
}

func TestArticleRejectsInvalidTransitions(t *testing.T) {
	tests := []struct {
		name   string
		status ArticleStatus
		action func(*Article) error
		want   error
	}{
		{"publish draft", StatusDraft, (*Article).Publish, ErrInvalidTransition},
		{"submit twice", StatusInReview, (*Article).SubmitForReview, ErrInvalidTransition},
		{"resubmit published", StatusPublished, (*Article).SubmitForReview, ErrInvalidTransition},
		{"publish twice", StatusPublished, (*Article).Publish, ErrInvalidTransition},
		{"return draft", StatusDraft, func(a *Article) error { return a.ReturnToDraft("note") }, ErrInvalidTransition},
		{"return published", StatusPublished, func(a *Article) error { return a.ReturnToDraft("note") }, ErrInvalidTransition},
		{"return without note", StatusInReview, func(a *Article) error { return a.ReturnToDraft("  ") }, ErrReviewNoteRequired},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before := Article{Status: tt.status}
			article := before
			if err := tt.action(&article); !errors.Is(err, tt.want) {
				t.Fatalf("error = %v; want %v", err, tt.want)
			}
			if article != before {
				t.Fatal("rejected transition modified the article")
			}
		})
	}
}
