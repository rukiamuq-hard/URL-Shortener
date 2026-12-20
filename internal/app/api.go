package app

import (
	"URLS/internal/auth"
	"URLS/internal/link"
	"URLS/internal/platform/jwtauth"

	"sync"

	//"URLS/internal/monetization"
	"URLS/internal/platform/config"
	"URLS/internal/platform/postgres"
	"URLS/pkg/shortcode"
	"context"

	"time"

	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
)

type APIApp struct {
	echo    *echo.Echo
	cfg     *config.Config
	service *link.Service
}

func NewApi(cfg *config.Config, pg *postgres.Postgres) (*APIApp, error) {
	e := echo.New()
	e.Use(middleware.Recover())

	publicLink := e.Group("")
	protectedLink := e.Group("", jwtauth.NewJWT(cfg.JWTSecret))

	tokenIssuer, err := jwtauth.NewIssuer(cfg.JWTSecret, cfg.JWTTTL)
	if err != nil {
		return nil, err
	}
	//adServ := monetization.NewMonetization()
	pkgSc := shortcode.NewShortcode()

	linkRepo := link.NewPostgresRepository(pg.DB)
	linkService := link.NewService(linkRepo, pkgSc)
	linkHandler := link.NewHandler(linkService)

	linkHandler.RegisterRoutes(publicLink, protectedLink)

	authRepo := auth.NewPostgresRepository(pg.DB)
	authService := auth.NewService(authRepo, tokenIssuer)
	authHandler := auth.NewHandler(authService)

	authHandler.RegisterRoutes(publicLink)

	return &APIApp{
		echo:    e,
		cfg:     cfg,
		service: linkService,
	}, nil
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
