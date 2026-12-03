package usecase

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"regexp"
	"strings"

	"runeterra-wiki/internal/domain"
)

var youtubeVideoID = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)

type ImageFiles interface {
	Save(io.Reader) (string, error)
	Remove(string) error
}

type ModelFiles interface {
	SaveModel(io.Reader) (string, error)
	Remove(string) error
}

func (s Editorial) UploadImage(ctx context.Context, role Role, files ImageFiles, title, sourceURL string, reader io.Reader) (domain.MediaAsset, error) {
	return s.uploadMedia(ctx, role, files.Save, files.Remove, domain.MediaAsset{
		Kind: domain.MediaImage, Title: title, SourceURL: sourceURL,
	}, reader)
}

func (s Editorial) UploadModel(ctx context.Context, role Role, files ModelFiles, title, sourceURL string, reader io.Reader) (domain.MediaAsset, error) {
	return s.uploadMedia(ctx, role, files.SaveModel, files.Remove, domain.MediaAsset{
		Kind: domain.MediaModel, Title: title, SourceURL: sourceURL,
	}, reader)
}

func (s Editorial) uploadMedia(ctx context.Context, role Role, save func(io.Reader) (string, error), remove func(string) error, asset domain.MediaAsset, reader io.Reader) (domain.MediaAsset, error) {
	if role != RoleEditor {
		return domain.MediaAsset{}, ErrForbidden
	}
	if err := ctx.Err(); err != nil {
		return domain.MediaAsset{}, err
	}
	key, err := save(reader)
	if err != nil {
		return domain.MediaAsset{}, err
	}
	asset.StorageKey = key
	saved, err := s.RegisterMedia(ctx, role, asset)
	// An invalid input guarantees rejection. A connection error can leave the
	// outcome unknown, so keep the file in case its metadata was committed.
	if errors.Is(err, ErrInvalidInput) {
		return domain.MediaAsset{}, errors.Join(err, remove(key))
	}
	return saved, err
}

// RegisterMedia saves metadata. Local storage keys come from the file adapter.
func (s Editorial) RegisterMedia(ctx context.Context, role Role, asset domain.MediaAsset) (domain.MediaAsset, error) {
	if role != RoleEditor {
		return domain.MediaAsset{}, ErrForbidden
	}

	asset.ID = 0
	asset.Title = strings.TrimSpace(asset.Title)
	asset.SourceURL = strings.TrimSpace(asset.SourceURL)
	switch asset.Kind {
	case domain.MediaYouTube:
		asset.YouTubeVideoID = strings.TrimSpace(asset.YouTubeVideoID)
		if !youtubeVideoID.MatchString(asset.YouTubeVideoID) || asset.StorageKey != "" {
			return domain.MediaAsset{}, fmt.Errorf("%w: invalid YouTube media", ErrInvalidInput)
		}
		asset.SourceURL = "https://www.youtube.com/watch?v=" + asset.YouTubeVideoID
	case domain.MediaImage, domain.MediaModel:
		if strings.TrimSpace(asset.StorageKey) == "" || asset.YouTubeVideoID != "" {
			return domain.MediaAsset{}, fmt.Errorf("%w: invalid local media", ErrInvalidInput)
		}
		if asset.SourceURL != "" {
			source, err := url.Parse(asset.SourceURL)
			if err != nil || source.Hostname() == "" || source.User != nil || (source.Scheme != "https" && source.Scheme != "http") {
				return domain.MediaAsset{}, fmt.Errorf("%w: invalid media source URL", ErrInvalidInput)
			}
		}
	default:
		return domain.MediaAsset{}, fmt.Errorf("%w: unknown media kind", ErrInvalidInput)
	}
	return s.store.InsertMedia(ctx, asset)
}
