//go:build integration

package integration

import (
	"context"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
)

// startPostgresContainer starts a disposable Postgres instance in Docker and returns the
// connection string and a stop function. The container stays up for the entire package run.
func startPostgresContainer(ctx context.Context) (dsn string, stop func(), err error) {
	ctr, err := postgres.Run(ctx, "postgres:16-alpine",
		postgres.WithDatabase("urlshortener_test"),
		postgres.WithUsername("postgres"),
		postgres.WithPassword("postgres"),
		postgres.BasicWaitStrategies(),
	)
	if err != nil {
		_ = testcontainers.TerminateContainer(ctr)
		return "", nil, err
	}

	stop = func() { _ = testcontainers.TerminateContainer(ctr) }

	dsn, err = ctr.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		stop()
		return "", nil, err
	}
	return dsn, stop, nil
}