//go:build unit

package cryptopay

import (
	"context"
	"database/sql"

	"github.com/Wei-Shaw/sub2api/internal/cryptopay/addresses"
)

type PermissionAuditPoolStoreForTest struct {
	addresses.PoolStore
	ExistingIDs          []int64
	AssignIDs            []int64
	CommittedAssignments int
	TopUpReads           int
	PoolInserts          int
}

func NewPermissionAuditAddressServiceForTest(db *sql.DB) (*AddressService, *PermissionAuditPoolStoreForTest) {
	pool := &PermissionAuditPoolStoreForTest{PoolStore: addresses.NewRepo(db)}
	return addresses.NewService(pool, nil), pool
}

func (s *PermissionAuditPoolStoreForTest) ExistingAssignment(ctx context.Context, userID int64, family string) (*addresses.Assignment, error) {
	s.ExistingIDs = append(s.ExistingIDs, userID)
	return s.PoolStore.ExistingAssignment(ctx, userID, family)
}

func (s *PermissionAuditPoolStoreForTest) AssignFromPool(ctx context.Context, userID int64, family string) (*addresses.Assignment, error) {
	s.AssignIDs = append(s.AssignIDs, userID)
	result, err := s.PoolStore.AssignFromPool(ctx, userID, family)
	if err == nil && result != nil {
		s.CommittedAssignments++
	}
	return result, err
}

func (s *PermissionAuditPoolStoreForTest) MaxDerivationIndex(ctx context.Context) (int64, error) {
	s.TopUpReads++
	return s.PoolStore.MaxDerivationIndex(ctx)
}

func (s *PermissionAuditPoolStoreForTest) InsertPoolBatch(ctx context.Context, family string, start int64, values []string) error {
	s.PoolInserts++
	return s.PoolStore.InsertPoolBatch(ctx, family, start, values)
}

// NewPermissionAuditServiceForTest constructs the real request service without
// starting workers, loading wallet material, or configuring network clients.
func NewPermissionAuditServiceForTest(addressService *AddressService, cfg CryptoConfig) *Service {
	return &Service{addresses: addressService, config: cfg}
}
