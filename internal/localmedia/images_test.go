package localmedia

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"io"
	"io/fs"
	"os"
	"strings"
	"testing"
)

func TestImagesRoundTrip(t *testing.T) {
	root := t.TempDir()
	store, err := NewImages(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })

	var data bytes.Buffer
	if err := png.Encode(&data, image.NewGray(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal(err)
	}
	key, err := store.Save(bytes.NewReader(data.Bytes()))
	if err != nil || !strings.HasSuffix(key, ".png") {
		t.Fatalf("save image = %q, %v", key, err)
	}
	file, err := store.Open(key)
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(file)
	file.Close()
	if err != nil || !bytes.Equal(got, data.Bytes()) {
		t.Fatalf("stored image did not round-trip: %v", err)
	}
	if err := store.Remove(key); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Open("../image.png"); !errors.Is(err, fs.ErrInvalid) {
		t.Fatalf("invalid image key: %v", err)
	}
	if _, err := store.Save(strings.NewReader("ordinary text")); !errors.Is(err, ErrInvalidImage) {
		t.Fatalf("non-image upload: %v", err)
	}
	if _, err := store.Save(strings.NewReader(strings.Repeat("a", MaxImageBytes+1))); !errors.Is(err, ErrImageTooLarge) {
		t.Fatalf("oversized upload: %v", err)
	}
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != 0 {
		t.Fatalf("unexpected files after rejected uploads and removal: %v, %v", entries, err)
	}
}
