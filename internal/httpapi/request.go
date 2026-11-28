package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"

	"runeterra-wiki/internal/domain"
	"runeterra-wiki/internal/usecase"
)

var errUnsupportedMediaType = errors.New("unsupported request content type")

func readJSON(w http.ResponseWriter, r *http.Request, value any) error {
	const maxJSONBytes = 256 << 10
	contentType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || contentType != "application/json" {
		return errUnsupportedMediaType
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxJSONBytes))
	decoder.DisallowUnknownFields()
	err = decoder.Decode(value)
	if err == nil {
		err = decoder.Decode(new(any))
		if errors.Is(err, io.EOF) {
			return nil
		}
	}
	var maxErr *http.MaxBytesError
	if errors.As(err, &maxErr) {
		return err
	}
	return usecase.ErrInvalidInput
}

func articleID(r *http.Request) (domain.ArticleID, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, usecase.ErrInvalidInput
	}
	return domain.ArticleID(id), nil
}
