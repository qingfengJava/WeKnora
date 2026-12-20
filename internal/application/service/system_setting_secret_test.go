package service

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
	"github.com/Tencent/WeKnora/internal/utils"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type memorySystemSettingRepo struct {
	mu   sync.Mutex
	rows map[string]*types.SystemSetting
}

func newMemorySystemSettingRepo() *memorySystemSettingRepo {
	return &memorySystemSettingRepo{rows: map[string]*types.SystemSetting{}}
}

func (r *memorySystemSettingRepo) Get(_ context.Context, key string) (*types.SystemSetting, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	row, ok := r.rows[key]
	if !ok {
		return nil, nil
	}
	copyRow := *row
	return &copyRow, nil
}

func (r *memorySystemSettingRepo) List(_ context.Context) ([]*types.SystemSetting, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]*types.SystemSetting, 0, len(r.rows))
	for _, row := range r.rows {
		copyRow := *row
		out = append(out, &copyRow)
	}
	return out, nil
}

func (r *memorySystemSettingRepo) Upsert(_ context.Context, row *types.SystemSetting) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	copyRow := *row
	r.rows[row.Key] = &copyRow
	return nil
}

func (r *memorySystemSettingRepo) Delete(_ context.Context, key string) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.rows[key]; !ok {
		return false, nil
	}
	delete(r.rows, key)
	return true, nil
}

type captureAuditService struct {
	interfaces.AuditLogService
	entries []*types.AuditLog
}

func (a *captureAuditService) Log(_ context.Context, entry *types.AuditLog) error {
	a.entries = append(a.entries, entry)
	return nil
}

const testSecretAESKey = "0123456789abcdef0123456789abcdef"

func newSecretSettingService(repo *memorySystemSettingRepo, audit interfaces.AuditLogService) *systemSettingService {
	return &systemSettingService{
		repo:       repo,
		audit:      audit,
		cache:      make(map[string]*types.SystemSetting),
		instanceID: "test-instance",
	}
}

func storedSecretString(t *testing.T, row *types.SystemSetting) string {
	t.Helper()
	var stored string
	require.NoError(t, json.Unmarshal(row.Value, &stored))
	return stored
}

func TestSecretSettingIsEncryptedAtRestMaskedInResponsesAndAudit(t *testing.T) {
	t.Setenv("SYSTEM_AES_KEY", testSecretAESKey)
	repo := newMemorySystemSettingRepo()
	audit := &captureAuditService{}
	svc := newSecretSettingService(repo, audit)
	ctx := context.Background()

	const plaintext = "feishu-app-secret-value"
	updated, err := svc.Update(ctx, "feishu.app_secret", plaintext)
	require.NoError(t, err)
	require.NotNil(t, updated)
	assert.True(t, updated.IsSecret)
	assert.JSONEq(t, `"`+secretSettingMask+`"`, string(updated.Value))
	assert.Equal(t, plaintext, svc.GetString(ctx, "feishu.app_secret", "", ""))

	stored := repo.rows["feishu.app_secret"]
	require.NotNil(t, stored)
	assert.True(t, stored.IsSecret)
	ciphertext := storedSecretString(t, stored)
	assert.True(t, strings.HasPrefix(ciphertext, utils.EncPrefix))
	assert.NotContains(t, ciphertext, plaintext)
	assert.NotContains(t, string(stored.Value), plaintext)

	list, err := svc.List(ctx)
	require.NoError(t, err)
	var listed *types.SystemSetting
	for _, row := range list {
		if row.Key == "feishu.app_secret" {
			listed = row
			break
		}
	}
	require.NotNil(t, listed)
	assert.True(t, listed.IsSecret)
	assert.JSONEq(t, `"`+secretSettingMask+`"`, string(listed.Value))

	got, err := svc.Get(ctx, "feishu.app_secret")
	require.NoError(t, err)
	assert.True(t, got.IsSecret)
	assert.JSONEq(t, `"`+secretSettingMask+`"`, string(got.Value))

	summaries := SummarizeSystemSettings([]*types.SystemSetting{stored}, "feishu.app_secret")
	require.Len(t, summaries, 1)
	assert.True(t, summaries[0].ValueHidden)
	assert.Empty(t, summaries[0].ValueJSON)

	require.Len(t, audit.entries, 1)
	details := string(audit.entries[0].Details)
	assert.Contains(t, details, "[REDACTED]")
	assert.NotContains(t, details, plaintext)
	assert.NotContains(t, details, ciphertext)

	resetAudit := &captureAuditService{}
	resetSvc := newSecretSettingService(repo, resetAudit)
	require.NoError(t, resetSvc.Reset(ctx, "feishu.app_secret"))
	require.Len(t, resetAudit.entries, 1)
	resetDetails := string(resetAudit.entries[0].Details)
	assert.Contains(t, resetDetails, "[REDACTED]")
	assert.NotContains(t, resetDetails, plaintext)
	assert.NotContains(t, resetDetails, ciphertext)
}

func TestSecretSettingRejectsMaskedPlaceholder(t *testing.T) {
	t.Setenv("SYSTEM_AES_KEY", testSecretAESKey)
	svc := newSecretSettingService(newMemorySystemSettingRepo(), nil)
	_, err := svc.Update(context.Background(), "feishu.app_secret", secretSettingMask)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "masked placeholder")
}

func TestSecretSettingRequiresAESKeyAndReadsFailClosed(t *testing.T) {
	t.Setenv("SYSTEM_AES_KEY", testSecretAESKey)
	repo := newMemorySystemSettingRepo()
	svc := newSecretSettingService(repo, nil)
	ctx := context.Background()
	_, err := svc.Update(ctx, "feishu.app_secret", "to-be-encrypted")
	require.NoError(t, err)

	stored := repo.rows["feishu.app_secret"]
	assert.Equal(t, "to-be-encrypted", svc.GetString(ctx, "feishu.app_secret", "", ""))

	t.Setenv("SYSTEM_AES_KEY", "")
	_, err = svc.Update(ctx, "feishu.app_secret", "plaintext-would-leak")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "SYSTEM_AES_KEY")
	assert.NotContains(t, storedSecretString(t, stored), "plaintext-would-leak")

	// Ciphertext that can no longer be decrypted (key missing/rotated) must
	// read as unconfigured rather than being returned verbatim.
	assert.Equal(t, "", svc.GetString(ctx, "feishu.app_secret", "", ""))
	readSvc := &systemSettingService{repo: repo}
	assert.Equal(t, "", readSvc.GetString(ctx, "feishu.app_secret", "", ""))

	t.Setenv("SYSTEM_AES_KEY", testSecretAESKey)
	assert.Equal(t, "to-be-encrypted", svc.GetString(ctx, "feishu.app_secret", "", ""))
}

func TestLegacyPlaintextSecretStillReadableThenEncrypted(t *testing.T) {
	t.Setenv("SYSTEM_AES_KEY", testSecretAESKey)
	row := &types.SystemSetting{
		Key:       "feishu.app_secret",
		Value:     types.JSON(`"legacy-plaintext-secret"`),
		ValueType: "string",
		Category:  "feishu",
	}
	repo := newMemorySystemSettingRepo()
	repo.rows[row.Key] = row
	ctx := context.Background()
	svc := &systemSettingService{repo: repo}

	assert.Equal(t, "legacy-plaintext-secret", svc.GetString(ctx, "feishu.app_secret", "", ""))

	list, err := svc.List(ctx)
	require.NoError(t, err)
	for _, listed := range list {
		if listed.Key == "feishu.app_secret" {
			assert.True(t, listed.IsSecret)
			assert.JSONEq(t, `"`+secretSettingMask+`"`, string(listed.Value))
			assert.NotContains(t, string(listed.Value), "legacy-plaintext-secret")
		}
	}

	svc.encryptLegacySecrets(ctx, []*types.SystemSetting{row})
	stored := repo.rows["feishu.app_secret"]
	require.NotNil(t, stored)
	assert.True(t, stored.IsSecret)
	ciphertext := storedSecretString(t, stored)
	assert.True(t, strings.HasPrefix(ciphertext, utils.EncPrefix))
	assert.NotContains(t, ciphertext, "legacy-plaintext-secret")
	assert.Equal(t, "legacy-plaintext-secret", svc.GetString(ctx, "feishu.app_secret", "", ""))
}
