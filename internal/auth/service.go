package auth

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

type TokenIssuer interface {
	Issue(subject string) (string, error)
}

type Service struct {
	pdb    Repository
	tokens TokenIssuer
}

func NewService(PDB Repository, tokens TokenIssuer) *Service {
	return &Service{
		pdb:    PDB,
		tokens: tokens,
	}
}

func (s *Service) Register(ctx context.Context, bind *BindUser) error {
	//reg
	dbCTX, cancel := context.WithTimeout(ctx, time.Second*5)
	defer cancel()

	ownerID := uuid.New()
	hashPass, err := bcrypt.GenerateFromPassword([]byte(bind.Password), bcrypt.DefaultCost)
	if err != nil {
		return ErrInvalidInput
	}

	regUser := Auth{
		Login:    bind.Login,
		Password: string(hashPass),
		Owner_id: ownerID,
	}

	err = s.pdb.Register(dbCTX, &regUser)
	if err != nil {
		return err
	}

	return nil
}

func (s *Service) Login(ctx context.Context, b *BindUser) (string, error) {
	dbCtx, cancel := context.WithTimeout(ctx, time.Second*5)
	defer cancel()

	pgUser, err := s.pdb.Login(dbCtx, &Auth{Login: b.Login})
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return "", ErrInvalidInput
		}
		return "", err
	}

	if err := bcrypt.CompareHashAndPassword([]byte(pgUser.Password), []byte(b.Password)); err != nil {
		return "", ErrIncorrectPassword
	}

	return s.tokens.Issue(pgUser.Owner_id.String())
}
