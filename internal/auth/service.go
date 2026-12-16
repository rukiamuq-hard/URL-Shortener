package auth

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
	"golang.org/x/crypto/bcrypt"
)

type Service struct {
	pdb Repository
}

func NewService(PDB Repository) *Service {
	return &Service{
		pdb: PDB,
	}
}

func (s *Service) Register(ctx context.Context, bind *User) error {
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

func (s *Service) Login(c *echo.Context) error {
	// login

	// check db
	// jwt
	return nil
}
