package auth

import "github.com/labstack/echo/v5"

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{
		svc: svc,
	}
}

func Register(e *echo.Echo) {
	// ROUTES
}
