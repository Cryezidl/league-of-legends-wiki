package localmedia

import (
	"crypto/rand"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"io/fs"
	"os"
	"regexp"

	_ "golang.org/x/image/webp"
)

const MaxImageBytes = 10 << 20

var (
	ErrImageTooLarge = errors.New("image exceeds the 10 MiB limit")
	ErrInvalidImage  = errors.New("image must be a PNG, JPEG, GIF, or WebP")
	imageKey         = regexp.MustCompile(`^[A-Z2-7]+\.(png|jpg|gif|webp)$`)
)

type Images struct {
	root *os.Root
}

func NewImages(path string) (*Images, error) {
	if err := os.MkdirAll(path, 0o700); err != nil {
		return nil, fmt.Errorf("create image directory: %w", err)
	}
	root, err := os.OpenRoot(path)
	if err != nil {
		return nil, fmt.Errorf("open image directory: %w", err)
	}
	return &Images{root: root}, nil
}

func (s *Images) Close() error {
	return s.root.Close()
}

func (s *Images) Save(reader io.Reader) (string, error) {
	id := rand.Text()
	pending := "upload-" + id
	file, err := s.root.OpenFile(pending, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "", fmt.Errorf("create staged image: %w", err)
	}
	defer s.root.Remove(pending)
	defer file.Close()

	size, err := io.Copy(file, io.LimitReader(reader, MaxImageBytes+1))
	if err != nil {
		return "", fmt.Errorf("write staged image: %w", err)
	}
	if size > MaxImageBytes {
		return "", ErrImageTooLarge
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return "", fmt.Errorf("rewind staged image: %w", err)
	}
	_, format, err := image.DecodeConfig(file)
	if err != nil {
		return "", ErrInvalidImage
	}

	var extension string
	switch format {
	case "jpeg":
		extension = ".jpg"
	case "png", "gif", "webp":
		extension = "." + format
	default:
		return "", ErrInvalidImage
	}
	if err := file.Sync(); err != nil {
		return "", fmt.Errorf("sync staged image: %w", err)
	}
	if err := file.Close(); err != nil {
		return "", fmt.Errorf("close staged image: %w", err)
	}
	key := id + extension
	if err := s.root.Rename(pending, key); err != nil {
		return "", fmt.Errorf("finish storing image: %w", err)
	}
	return key, nil
}

func (s *Images) Open(key string) (*os.File, error) {
	if !imageKey.MatchString(key) {
		return nil, fs.ErrInvalid
	}
	return s.root.Open(key)
}

func (s *Images) Remove(key string) error {
	if !imageKey.MatchString(key) {
		return fs.ErrInvalid
	}
	return s.root.Remove(key)
}
