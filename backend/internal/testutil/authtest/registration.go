// Package authtest assembles database-backed fixtures for authentication tests.
package authtest

import (
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/repository"
	"github.com/Wei-Shaw/sub2api/internal/service"
)

// NewRegistrationRepositories uses the same database for users and invitations.
func NewRegistrationRepositories(client *dbent.Client) (service.UserRepository, service.RedeemCodeRepository) {
	return repository.NewUserRepository(client, client.DB()), repository.NewRedeemCodeRepository(client)
}
