package task

import (
	"encoding/json"
	"net/http"

	"loop.com/server/internal/httpx"
)

type Handler struct {
	repository *Repository
}

func NewHandler(repository *Repository) *Handler {
	return &Handler{
		repository: repository,
	}
}

func (h *Handler) GetAll(w http.ResponseWriter, r *http.Request) {
	tasks, err := h.repository.GetAll()

	if err != nil {
		httpx.Error(
			w,
			http.StatusInternalServerError,
			"failed_to_get_tasks",
			err.Error(),
		)
		return
	}

	json.NewEncoder(w).Encode(tasks)
}
