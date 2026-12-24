package auth

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/markbates/goth/gothic"
	"loop.com/server/internal/httpx"
	platformerrors "loop.com/server/internal/platform/errors"
	"loop.com/server/internal/user"
)

type Handler struct {
	service    *Service
	printToken bool
}

// NewHandler creates the sign-in handler. printToken logs each JWT, for development only.
func NewHandler(service *Service, printToken bool) *Handler {
	return &Handler{
		service:    service,
		printToken: printToken,
	}
}

func (h *Handler) Begin(w http.ResponseWriter, r *http.Request) {
	gothic.BeginAuthHandler(w, withProvider(r))
}

func (h *Handler) Callback(w http.ResponseWriter, r *http.Request) {
	data, err := gothic.CompleteUserAuth(w, withProvider(r))

	if err != nil {
		httpx.WriteError(w, err, platformerrors.AuthenticationRejected)
		return
	}

	identity := user.AuthIdentity{
		Provider:       data.Provider,
		ProviderUserID: data.UserID,
	}

	user := user.User{
		Email:     data.Email,
		Name:      strings.TrimSpace(data.FirstName + " " + data.LastName),
		AvatarURL: data.AvatarURL,
	}

	token, err := h.service.Authenticate(
		r.Context(),
		identity,
		user,
	)
	if err != nil {
		httpx.WriteError(w, err, platformerrors.AuthenticationFailed)
		return
	}

	callbackUrl := url.URL{
		Scheme: "loop",
		Host:   "auth",
		Path:   "/callback",
		RawQuery: url.Values{
			"token": []string{token},
		}.Encode(),
	}

	if h.printToken {
		print("------------------------JWT-----------------------", "\n")
		print(token, "\n")
		print("------------------------JWT-----------------------", "\n")
	}

	http.Redirect(
		w,
		r,
		callbackUrl.String(),
		http.StatusFound,
	)
}

func withProvider(r *http.Request) *http.Request {
	provider := chi.URLParam(r, "provider")
	request := r.Clone(r.Context())
	query := request.URL.Query()
	query.Set("provider", provider)
	request.URL.RawQuery = query.Encode()

	return request
}
