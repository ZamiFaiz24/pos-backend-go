package service

import (
	"context"
	"errors"
	"fmt"

	"golang.org/x/crypto/bcrypt"

	"github.com/ZamiFaiz24/pos-backend-go/internal/apperror"
	"github.com/ZamiFaiz24/pos-backend-go/internal/auth"
	"github.com/ZamiFaiz24/pos-backend-go/internal/model"
	"github.com/ZamiFaiz24/pos-backend-go/internal/repository"
)

type AuthService struct {
	users  *repository.UserRepo
	tokens *repository.TokenRepo
}

func NewAuthService(users *repository.UserRepo, tokens *repository.TokenRepo) *AuthService {
	return &AuthService{users: users, tokens: tokens}
}

type LoginResult struct {
	User  model.User
	Token string
}

// Login returns the same error for an unknown email and a wrong password,
// so the response does not reveal which emails exist.
func (s *AuthService) Login(ctx context.Context, email, password string) (LoginResult, error) {
	user, err := s.users.FindByEmail(ctx, email)
	if errors.Is(err, apperror.ErrNotFound) {
		return LoginResult{}, apperror.ErrInvalidCredentials
	}
	if err != nil {
		return LoginResult{}, err
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		return LoginResult{}, apperror.ErrInvalidCredentials
	}

	plain, err := auth.NewToken()
	if err != nil {
		return LoginResult{}, err
	}

	id, err := s.tokens.Create(ctx, user.ID, "login", auth.HashToken(plain))
	if err != nil {
		return LoginResult{}, err
	}

	// The client gets "{id}|{plain}". The database only keeps the hash.
	return LoginResult{User: user, Token: fmt.Sprintf("%d|%s", id, plain)}, nil
}

func (s *AuthService) Logout(ctx context.Context, tokenID int64) error {
	return s.tokens.Delete(ctx, tokenID)
}