package localmedia

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
)

const MaxModelBytes = 25 << 20

var (
	ErrModelTooLarge = errors.New("model exceeds the 25 MiB limit")
	ErrInvalidModel  = errors.New("invalid or non-self-contained GLB 2.0")
)

func (s *Images) SaveModel(reader io.Reader) (string, error) {
	return s.save(reader, MaxModelBytes, ErrModelTooLarge, modelExtension)
}

func modelExtension(file *os.File, size int64) (string, error) {
	var header [20]byte
	if _, err := io.ReadFull(file, header[:]); err != nil ||
		string(header[:4]) != "glTF" || binary.LittleEndian.Uint32(header[4:8]) != 2 ||
		int64(binary.LittleEndian.Uint32(header[8:12])) != size || string(header[16:20]) != "JSON" {
		return "", ErrInvalidModel
	}
	jsonSize := int64(binary.LittleEndian.Uint32(header[12:16]))
	remaining := size - int64(len(header)) - jsonSize
	if jsonSize == 0 || jsonSize%4 != 0 || remaining < 0 {
		return "", ErrInvalidModel
	}
	type resource struct {
		URI string `json:"uri"`
	}
	var document struct {
		Asset struct {
			Version string `json:"version"`
		} `json:"asset"`
		Buffers []resource        `json:"buffers"`
		Images  []resource        `json:"images"`
		Meshes  []json.RawMessage `json:"meshes"`
	}
	metadata := make([]byte, jsonSize)
	if _, err := io.ReadFull(file, metadata); err != nil ||
		json.Unmarshal(metadata, &document) != nil || document.Asset.Version != "2.0" || len(document.Meshes) == 0 {
		return "", ErrInvalidModel
	}
	for _, resources := range [][]resource{document.Buffers, document.Images} {
		for _, resource := range resources {
			if resource.URI != "" && !strings.HasPrefix(resource.URI, "data:") {
				return "", ErrInvalidModel
			}
		}
	}

	var chunk [8]byte
	for remaining > 0 {
		if remaining < int64(len(chunk)) {
			return "", ErrInvalidModel
		}
		if _, err := io.ReadFull(file, chunk[:]); err != nil {
			return "", ErrInvalidModel
		}
		length := int64(binary.LittleEndian.Uint32(chunk[:4]))
		remaining -= int64(len(chunk))
		if length%4 != 0 || length > remaining {
			return "", ErrInvalidModel
		}
		if _, err := file.Seek(length, io.SeekCurrent); err != nil {
			return "", err
		}
		remaining -= length
	}
	return ".glb", nil
}
