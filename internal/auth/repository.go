package auth

import (
	"database/sql"
)

type Repository interface {
}

type PostgresRepository struct {
	Db *sql.DB
}

func NewPostgresRepository(Db *sql.DB) *PostgresRepository {
	return &PostgresRepository{
		Db: Db,
	}
}
