package jwtauth

import (
	"time"

	"github.com/google/uuid"

	"github.com/golang-jwt/jwt/v5"
	echojwt "github.com/labstack/echo-jwt/v5"
	"github.com/labstack/echo/v5"
)

type Issuer struct {
	secret []byte
	ttl    time.Duration
}

func NewIssuer(secret string, ttl string) (*Issuer, error) {
	d, err := time.ParseDuration(ttl)
	if err != nil {
		return nil, err
	}

	return &Issuer{secret: []byte(secret), ttl: d}, nil
}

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

func (i *Issuer) Issue(subject string) (string, error) {
	now := time.Now()

	claims := jwt.RegisteredClaims{
		Subject:   subject,
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(i.ttl)),
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(i.secret)
}
