package jwtauth

import (
	"github.com/google/uuid"

	"github.com/golang-jwt/jwt/v5"
	echojwt "github.com/labstack/echo-jwt/v5"
	"github.com/labstack/echo/v5"
)

func NewJWT(secret string) echo.MiddlewareFunc {
	return echojwt.WithConfig(echojwt.Config{
		SigningKey: []byte(secret),
		NewClaimsFunc: func(c *echo.Context) jwt.Claims {
			return &jwt.RegisteredClaims{}
		},
		SuccessHandler: func(c *echo.Context) error {
			token, err := echo.ContextGet[*jwt.Token](c, "user")
			if err != nil {
				return echo.ErrUnauthorized
			}
			claims, ok := token.Claims.(*jwt.RegisteredClaims)
			if !ok {
				return echo.ErrUnauthorized
			}
			id, err := uuid.Parse(claims.Subject)
			if err != nil {
				return echo.ErrUnauthorized
			}
			c.Set("owner_id", id)
			return nil
		},
	})
}

func OwnerID(c *echo.Context) (uuid.UUID, error) {
	id, err := echo.ContextGet[uuid.UUID](c, "owner_id")
	return id, err
}
