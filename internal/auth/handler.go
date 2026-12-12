package auth

import (
	"net/http"

	"github.com/labstack/echo/v5"
)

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
	var u User
	if ok := c.Bind(&u); ok != nil {
		return echo.ErrBadRequest
	}

	return c.JSON(http.StatusCreated, u)
}

func (h *Handler) Login(c *echo.Context) error {
	return nil
}
