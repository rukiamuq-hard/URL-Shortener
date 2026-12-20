package auth

import (
	"URLS/pkg/httpresponse"
	"errors"
	"log/slog"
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

func (h *Handler) fail(c *echo.Context, err error) error { // for processing errors
	switch {
	case errors.Is(err, ErrInvalidInput):
		return c.JSON(http.StatusBadRequest, httpresponse.Error("Bad request"))
	case errors.Is(err, ErrCodeTaken):
		return c.JSON(http.StatusConflict, httpresponse.Error("Login already taken"))
	case errors.Is(err, ErrNotFound):
		return c.JSON(http.StatusNotFound, httpresponse.Error("Incorrect Login"))
	case errors.Is(err, ErrExpired):
		return c.JSON(http.StatusGone, httpresponse.Error("Link expired"))
	case errors.Is(err, ErrIncorrectPassword):
		return c.JSON(http.StatusUnauthorized, httpresponse.Error("Incorrect Password"))
	default:
		slog.Error("link handler", "err", err)
		return c.JSON(http.StatusInternalServerError, httpresponse.Error("Server error"))
	}
}

func (h *Handler) RegisterRoutes(public *echo.Group) {
	public.POST("/login", h.Login)
	public.POST("/register", h.Register)
}

func (h *Handler) Register(c *echo.Context) error {
	var u BindUser
	if ok := c.Bind(&u); ok != nil {
		return echo.ErrBadRequest
	}

	if err := h.svc.Register(c.Request().Context(), &u); err != nil {
		return h.fail(c, err)
	}

	return c.Redirect(http.StatusCreated, "/login")
}

func (h *Handler) Login(c *echo.Context) error {
	var u BindUser
	if ok := c.Bind(&u); ok != nil {
		return echo.ErrBadRequest
	}

	token, err := h.svc.Login(c.Request().Context(), &u)
	if err != nil {
		h.fail(c, err)
	}

	return c.JSON(http.StatusOK, map[string]any{
		"access_token": token,
		"token_type":   "Bearer",
	})
}
