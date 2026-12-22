package task

import (
	"github.com/go-chi/chi/v5"
	platformAuth "loop.com/server/internal/platform/auth"
)

func RegisterRoutes(r chi.Router, handler *Handler, jwtService *platformAuth.JWTService) {
	r.With(jwtService.Middleware).Route("/tasks", func(r chi.Router) {
		r.Get("/", handler.GetAll)
	})
	r.With(jwtService.Middleware).Get("/users/me/task-pool", handler.GetPool)
	r.With(jwtService.Middleware).Put("/users/me/task-pool", handler.UpdatePool)
}
