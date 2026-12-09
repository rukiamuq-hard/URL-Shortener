package auth

import (
	"URLS/pkg/httpresponse"
	"errors"
	"github.com/labstack/echo/v5"
	"log/slog"
	"net/http"
)

type Service struct {
	pdb Repository
}

func NewService(PDB Repository) *Service {
	return &Service{
		pdb: PDB,
	}
}

func (h *Handler) fail(c *echo.Context, err error) error { // for processing errors
	switch {
	case errors.Is(err, ErrInvalidInput):
		return c.JSON(http.StatusBadRequest, httpresponse.Error("Bad request"))
	case errors.Is(err, ErrCodeTaken):
		return c.JSON(http.StatusConflict, httpresponse.Error("Code already taken"))
	case errors.Is(err, ErrNotFound):
		return c.JSON(http.StatusNotFound, httpresponse.Error("Not found"))
	case errors.Is(err, ErrExpired):
		return c.JSON(http.StatusGone, httpresponse.Error("Link expired"))
	default:
		slog.Error("link handler", "err", err)
		return c.JSON(http.StatusInternalServerError, httpresponse.Error("Server error"))
	}
}

func (s *Service) Register(c *echo.Context) error {
	//reg

	// store to db
	// jwt
	return nil
}

func (s *Service) Login(c *echo.Context) error {
	// login

	// check db
	// jwt
	return nil
}
