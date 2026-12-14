package task

import (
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

type GetAllResponse struct {
	Tasks []Task `json:"tasks"`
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

	httpx.JSON(w, http.StatusOK, GetAllResponse{Tasks: tasks})
}
