package httpapi

import (
	"context"
	"net/http"

	"runeterra-wiki/internal/domain"
	"runeterra-wiki/internal/usecase"
)

const editorialArticles = "/api/editorial/articles"
const editorialPublished = "/api/editorial/published/{slug}"

type editorialHandler struct {
	service usecase.Editorial
	images  editorialImages
}

type editorialImages interface {
	usecase.ImageFiles
	usecase.ModelFiles
	ImageReader
}

func RegisterEditorial(mux *http.ServeMux, service usecase.Editorial, auth usecase.Auth, images editorialImages, secureCookie bool) {
	h := editorialHandler{service: service, images: images}
	login := authHandler{service: auth, secureCookie: secureCookie}
	protection := http.NewCrossOriginProtection()
	protection.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeError(w, r, usecase.ErrForbidden)
	}))
	mux.Handle("POST /api/auth/login", protection.Handler(http.HandlerFunc(login.login)))
	mux.Handle("POST /api/auth/logout", protection.Handler(http.HandlerFunc(login.logout)))
	mux.Handle("GET /api/auth/session", login.require("", func(w http.ResponseWriter, _ *http.Request, user usecase.User) {
		writeJSON(w, http.StatusOK, sessionUser(user))
	}))
	mux.Handle("GET "+editorialArticles, login.require("", h.queue))
	mux.Handle("GET "+editorialArticles+"/{id}", login.require("", h.article))
	mux.Handle("GET "+editorialArticles+"/{id}/media/{mediaID}", login.require("", h.attachment))
	mux.Handle("GET "+editorialArticles+"/{id}/media/{mediaID}/file", login.require("", h.attachmentFile))
	mux.Handle("GET /api/editorial/references/{slug}", login.require(usecase.RoleEditor, h.reference))
	mux.Handle("GET "+editorialPublished, login.require(usecase.RoleEditor, h.publishedArticle))

	write := func(pattern string, role usecase.Role, action func(http.ResponseWriter, *http.Request, usecase.User)) {
		mux.Handle(pattern, protection.Handler(login.require(role, action)))
	}
	write("POST "+editorialArticles, usecase.RoleEditor, h.create)
	write("PUT "+editorialArticles+"/{id}", usecase.RoleEditor, h.update)
	write("PATCH "+editorialPublished, usecase.RoleEditor, h.updatePublished)
	write("POST "+editorialArticles+"/{id}/submit", usecase.RoleEditor, h.revisionAction(service.Submit))
	write("POST "+editorialArticles+"/{id}/return", usecase.RoleModerator, h.returnDraft)
	write("POST "+editorialArticles+"/{id}/publish", usecase.RoleModerator, h.revisionAction(service.Publish))
	write("POST /api/editorial/media/images", usecase.RoleEditor, h.uploadFile(domain.MediaImage))
	write("POST /api/editorial/media/models", usecase.RoleEditor, h.uploadFile(domain.MediaModel))
	write("POST /api/editorial/media/youtube", usecase.RoleEditor, h.addYouTube)
}

func (h editorialHandler) queue(w http.ResponseWriter, r *http.Request, user usecase.User) {
	_, page, err := paginatedQuery(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	records, err := h.service.Queue(r.Context(), user.Role, page)
	if err != nil {
		writeError(w, r, err)
		return
	}
	items := make([]managedSummary, 0, len(records))
	for _, record := range records {
		items = append(items, managedSummary{cardResponse(record.ArticleCard), record.ID, record.Revision})
	}
	writeJSON(w, http.StatusOK, itemList[managedSummary]{Items: items})
}

func (h editorialHandler) article(w http.ResponseWriter, r *http.Request, user usecase.User) {
	id, err := articleID(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	record, err := h.service.Article(r.Context(), user.Role, id)
	writeManagedArticle(w, r, http.StatusOK, record, err)
}

func (h editorialHandler) publishedArticle(w http.ResponseWriter, r *http.Request, user usecase.User) {
	record, err := h.service.PublishedArticle(r.Context(), user.Role, r.PathValue("slug"))
	writeManagedArticle(w, r, http.StatusOK, record, err)
}

func (h editorialHandler) updatePublished(w http.ResponseWriter, r *http.Request, user usecase.User) {
	var edit usecase.PublishedEdit
	if err := readJSON(w, r, &edit); err != nil {
		writeError(w, r, err)
		return
	}
	record, err := h.service.EditPublished(r.Context(), user.Role, r.PathValue("slug"), edit)
	writeManagedArticle(w, r, http.StatusOK, record, err)
}

func (h editorialHandler) reference(w http.ResponseWriter, r *http.Request, user usecase.User) {
	record, err := h.service.Reference(r.Context(), user.Role, r.PathValue("slug"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		articleCard
		ID domain.ArticleID `json:"id"`
	}{cardResponse(record.ArticleCard), record.ID})
}

func (h editorialHandler) create(w http.ResponseWriter, r *http.Request, user usecase.User) {
	var draft draftBody
	if err := readJSON(w, r, &draft); err != nil {
		writeError(w, r, err)
		return
	}
	record, err := h.service.CreateDraft(r.Context(), user.Role, draft.input())
	writeManagedArticle(w, r, http.StatusCreated, record, err)
}

func (h editorialHandler) update(w http.ResponseWriter, r *http.Request, user usecase.User) {
	id, err := articleID(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	var payload struct {
		draftBody
		Revision int64 `json:"revision"`
	}
	if err := readJSON(w, r, &payload); err != nil {
		writeError(w, r, err)
		return
	}
	record, err := h.service.EditDraft(r.Context(), user.Role, id, payload.Revision, payload.input())
	writeManagedArticle(w, r, http.StatusOK, record, err)
}

func (h editorialHandler) revisionAction(action func(context.Context, usecase.Role, domain.ArticleID, int64) error) func(http.ResponseWriter, *http.Request, usecase.User) {
	return func(w http.ResponseWriter, r *http.Request, user usecase.User) {
		id, err := articleID(r)
		if err != nil {
			writeError(w, r, err)
			return
		}
		var payload struct {
			Revision int64 `json:"revision"`
		}
		if err := readJSON(w, r, &payload); err != nil {
			writeError(w, r, err)
			return
		}
		writeAction(w, r, action(r.Context(), user.Role, id, payload.Revision))
	}
}

func (h editorialHandler) returnDraft(w http.ResponseWriter, r *http.Request, user usecase.User) {
	id, err := articleID(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	var payload struct {
		Revision int64  `json:"revision"`
		Note     string `json:"note"`
	}
	if err := readJSON(w, r, &payload); err != nil {
		writeError(w, r, err)
		return
	}
	writeAction(w, r, h.service.Return(r.Context(), user.Role, id, payload.Revision, payload.Note))
}

func writeManagedArticle(w http.ResponseWriter, r *http.Request, status int, record usecase.ManagedArticle, err error) {
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, status, managedArticleResponse(record))
}

func writeAction(w http.ResponseWriter, r *http.Request, err error) {
	if err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
