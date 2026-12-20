package auth

import (
	"context"
	"database/sql"
	"errors"
	"github.com/jackc/pgx/v5/pgconn"
)

type Repository interface {
	Register(ctx context.Context, user *Auth) error
	Login(ctx context.Context, user *Auth) (*Auth, error)
}

type PostgresRepository struct {
	Db *sql.DB
}

func NewPostgresRepository(Db *sql.DB) *PostgresRepository {
	return &PostgresRepository{
		Db: Db,
	}
}

func (PR *PostgresRepository) Register(ctx context.Context, user *Auth) error {
	_, err := PR.Db.ExecContext(ctx, `INSERT INTO users(id, login, password_hash) VALUES($1, $2, $3)`,
		&user.Owner_id, &user.Login, &user.Password)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "users_login_key" {
			return ErrCodeTaken
		}
	}
	return err
}

func (PR *PostgresRepository) Login(ctx context.Context, user *Auth) (*Auth, error) {
	var u Auth
	err := PR.Db.QueryRowContext(ctx, `SELECT id, login, password_hash FROM users WHERE login = $1`, user.Login).
		Scan(&u.Owner_id, &u.Login, &u.Password)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, ErrNotFound
		}
		return nil, err
	}

	return &u, nil
}
