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

func (h *Handler) RegisterRoutes(public *echo.Group) {
	public.POST("/login", h.Login)
	public.POST("/register", h.Register)
}

func (h *Handler) Register(c *echo.Context) error {
	//return all post bind
	return nil
}

func (h *Handler) Login(c *echo.Context) error {
	return nil
}
