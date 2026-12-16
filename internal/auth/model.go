package auth

import (
	"time"

	"github.com/google/uuid"
)

type User struct {
	Login    string `json:"login"`
	Password string `json:"password"`
}

type Auth struct {
	Owner_id   uuid.UUID
	Login      string
	Password   string
	Created_At time.Time
}
