package auth

import ()

type Service struct {
	pdb Repository
}

func NewService(PDB Repository) *Service {
	return &Service{
		pdb: PDB,
	}
}
