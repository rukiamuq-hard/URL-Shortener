package app

import (
	"URLS/internal/link"
	"sync"

	//"URLS/internal/monetization"
	"URLS/internal/platform/config"
	"URLS/internal/platform/postgres"
	"URLS/pkg/shortcode"
	"context"

	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/labstack/echo-jwt/v5"
	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
)

type APIApp struct {
	echo    *echo.Echo
	cfg     *config.Config
	service *link.Service
}

func NewApi(cfg *config.Config, pg *postgres.Postgres) *APIApp {
	e := echo.New()
	e.Use(middleware.Recover())
	auth := echojwt.WithConfig(echojwt.Config{
		SigningKey: []byte(cfg.JWTSecret),
		NewClaimsFunc: func(c *echo.Context) jwt.Claims {
			return &jwt.RegisteredClaims{}
		},
	})

	//adServ := monetization.NewMonetization()
	linkRepo := link.NewPostgresRepository(pg.DB)
	pkgSc := shortcode.NewShortcode()
	linkService := link.NewService(linkRepo, pkgSc)
	linkHandler := link.NewHandler(linkService)

	linkHandler.Register(e, auth)

	return &APIApp{
		echo:    e,
		cfg:     cfg,
		service: linkService,
	}
}

func (a *APIApp) Run(ctx context.Context) error {
	sc := echo.StartConfig{
		Address:         a.cfg.HTTPAddr,
		GracefulTimeout: 5 * time.Second,
	}

	var wg sync.WaitGroup
	wg.Add(1)

	cleanupInterval := time.Minute
	go func() {
		defer wg.Done()
		a.service.Cleaner(ctx, cleanupInterval)
	}()
	err := sc.Start(ctx, a.echo)
	wg.Wait()

	return err
}
