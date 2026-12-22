//go:build unit

package routes

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/cryptopay"
	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type permissionAuditKeyRepo struct {
	service.UserPersonalAPIKeyRepository
	record service.UserPersonalAPIKey
}

func (r *permissionAuditKeyRepo) GetByHash(_ context.Context, hash string) (*service.UserPersonalAPIKey, error) {
	if hash != r.record.KeyHash {
		return nil, service.ErrUserPersonalAPIKeyNotFound
	}
	copy := r.record
	return &copy, nil
}

func (*permissionAuditKeyRepo) TouchLastUsed(context.Context, int64, string, string, time.Time) error {
	return nil
}

const permissionAuditLookup = "SELECT id, user_id, chain, address, derivation_index, status FROM deposit_addresses WHERE user_id = $1 AND chain = $2 ORDER BY (status = 'active') DESC, id DESC LIMIT 1"
const permissionAuditAddress = "0x1111111111111111111111111111111111111111"

func permissionAuditExpectAddress(mock sqlmock.Sqlmock, existing bool) {
	columns := []string{"id", "user_id", "chain", "address", "derivation_index", "status"}
	rows := sqlmock.NewRows(columns)
	if existing {
		rows.AddRow(701, 42, "evm", permissionAuditAddress, 7, "active")
	}
	mock.ExpectQuery(permissionAuditLookup).WithArgs(int64(42), "evm").WillReturnRows(rows)
	if existing {
		return
	}
	mock.ExpectBegin()
	mock.ExpectExec("SELECT pg_advisory_xact_lock(hashtextextended('crypto.deposit_assignment:' || $1::bigint::text || ':' || $2::text, 0))").
		WithArgs(int64(42), "evm").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(permissionAuditLookup).WithArgs(int64(42), "evm").WillReturnRows(sqlmock.NewRows(columns))
	mock.ExpectQuery("SELECT id, derivation_index, address FROM crypto_address_pool WHERE chain_family = $1 AND status = 'free' ORDER BY derivation_index FOR UPDATE SKIP LOCKED LIMIT 1").
		WithArgs("evm").WillReturnRows(sqlmock.NewRows([]string{"id", "derivation_index", "address"}).AddRow(801, 7, permissionAuditAddress))
	mock.ExpectQuery("INSERT INTO deposit_addresses (user_id, chain, address, derivation_index, status) VALUES ($1, $2, $3, $4, 'active') ON CONFLICT (user_id, chain) WHERE status = 'active' DO NOTHING RETURNING id").
		WithArgs(int64(42), "evm", permissionAuditAddress, int64(7)).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(701))
	mock.ExpectExec("UPDATE crypto_address_pool SET status = 'assigned', assigned_user_id = $1, assigned_at = NOW() WHERE id = $2").
		WithArgs(int64(42), int64(801)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
}

func TestPersonalAPIKeyDepositInitializationRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	t.Setenv("CRYPTO_ADMIN_TEST_MODE", "false")
	t.Setenv("CRYPTO_INSTANCE_ENABLED", "true")
	type routeCase struct {
		name, path                            string
		personal, write, existing, safe, post bool
	}
	cases := []routeCase{}
	for _, path := range []string{"deposit-addresses", "deposit-info"} {
		for _, existing := range []bool{false, true} {
			for _, write := range []bool{false, true} {
				cases = append(cases, routeCase{fmt.Sprintf("uak_%s_write_%v_existing_%v", path, write, existing), path, true, write, existing, false, false})
			}
			cases = append(cases, routeCase{fmt.Sprintf("jwt_%s_existing_%v", path, existing), path, false, false, existing, false, false})
		}
	}
	for _, write := range []bool{false, true} {
		cases = append(cases, routeCase{fmt.Sprintf("uak_safe_network_status_write_%v", write), "deposit-network-status", true, write, false, true, false})
		cases = append(cases, routeCase{fmt.Sprintf("uak_create_shared_order_stays_denied_write_%v", write), "shared-orders", true, write, false, false, true})
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
			require.NoError(t, err)
			defer db.Close()
			addressService, pool := cryptopay.NewPermissionAuditAddressServiceForTest(db)
			cryptoConfig := cryptopay.DefaultCryptoConfig()
			cryptoConfig.Enabled = true
			cryptoConfig.Chains = []string{cryptopay.ChainBSC}
			cryptoConfig.CreditRateMode = cryptopay.CreditRateModeCustom
			encoded, err := json.Marshal(cryptoConfig)
			require.NoError(t, err)
			settings := service.NewSettingService(&cryptoRouteSettingsRepo{values: map[string]string{cryptopay.SettingKeyCryptoConfig: string(encoded), service.SettingKeyBackendModeEnabled: "false"}}, nil)
			cryptoService := cryptopay.NewPermissionAuditServiceForTest(addressService, cryptoConfig)
			cfg := &config.Config{JWT: config.JWTConfig{Secret: "local-only-permission-audit-signing-key", ExpireHour: 1}, Totp: config.TotpConfig{EncryptionKeyConfigured: true}}
			now := time.Now()
			user := &service.User{ID: 42, Email: "local-user@example.test", Role: service.RoleUser, Status: service.StatusActive, TokenVersion: 1, TokenVersionResolved: true, LastActiveAt: &now}
			users := service.NewUserService(&cryptoRouteUserRepo{user: user}, nil, nil, nil)
			rawKey := service.UserPersonalAPIKeyPrefix + strings.Repeat("ab", 32)
			keyService := service.NewUserPersonalAPIKeyService(&permissionAuditKeyRepo{record: service.UserPersonalAPIKey{UserID: 42, KeyHash: service.HashUserPersonalAPIKey(rawKey), KeyPrefix: service.MaskUserPersonalAPIKey(rawKey), AllowAPIKeyWrite: tc.write}}, nil)
			auth := service.NewAuthService(nil, nil, nil, nil, cfg, nil, nil, nil, nil, nil, nil, nil, nil)
			authMiddleware := middleware.ProvideJWTAuthMiddleware(auth, users, nil, nil, keyService, nil)
			cryptoHandler := handler.NewCryptoHandler(addressService, settings, cryptoService, nil, cfg)
			depositHandler := handler.NewCryptoDepositHandler(cryptoService)
			router := gin.New()
			RegisterCryptoRoutes(router.Group("/api/v1"), cryptoHandler, depositHandler, authMiddleware, middleware.NewKeyRotationGateMiddleware(nil, nil), settings, nil)
			denied := tc.post || (tc.personal && !tc.safe)
			if !denied && !tc.safe {
				permissionAuditExpectAddress(mock, tc.existing)
			}
			method := http.MethodGet
			if tc.post {
				method = http.MethodPost
			}
			req := httptest.NewRequest(method, "/api/v1/crypto/"+tc.path+"?user_id=99", nil)
			req.Header.Set("X-User-ID", "99")
			if tc.personal {
				req.Header.Set("X-API-Key", rawKey)
			} else {
				token, err := auth.GenerateToken(context.Background(), user)
				require.NoError(t, err)
				req.Header.Set("Authorization", "Bearer "+token)
			}
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if denied {
				require.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())
				require.Contains(t, rec.Body.String(), "PERSONAL_API_KEY_FORBIDDEN")
				require.Empty(t, pool.ExistingIDs)
				require.Empty(t, pool.AssignIDs)
				require.Zero(t, pool.CommittedAssignments)
			} else {
				require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
				if tc.safe {
					require.Empty(t, pool.ExistingIDs)
					require.Empty(t, pool.AssignIDs)
					require.Zero(t, pool.CommittedAssignments)
				} else {
					require.Contains(t, rec.Body.String(), permissionAuditAddress)
					require.Equal(t, []int64{42}, pool.ExistingIDs)
					if tc.existing {
						require.Empty(t, pool.AssignIDs)
						require.Zero(t, pool.CommittedAssignments)
					} else {
						require.Equal(t, []int64{42}, pool.AssignIDs)
						require.Equal(t, 1, pool.CommittedAssignments)
					}
				}
			}
			require.Zero(t, pool.TopUpReads)
			require.Zero(t, pool.PoolInserts)
			require.NoError(t, mock.ExpectationsWereMet())
			t.Logf("status=%d existing_calls=%d assign_calls=%d committed_assignments=%d topup_reads=%d pool_inserts=%d", rec.Code, len(pool.ExistingIDs), len(pool.AssignIDs), pool.CommittedAssignments, pool.TopUpReads, pool.PoolInserts)
		})
	}
}
