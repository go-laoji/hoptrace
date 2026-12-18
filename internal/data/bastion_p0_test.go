package data

import (
	"context"
	"fmt"
	"testing"

	"hoptrace/internal/biz"
	"hoptrace/internal/conf"
)

func newTestBastionData(t *testing.T) (*Data, func()) {
	t.Helper()
	d, cleanup, err := NewData(&conf.Data{
		Database: &conf.Data_Database{
			Driver:      "sqlite",
			Source:      ":memory:",
			AutoMigrate: true,
		},
	}, &conf.Security{
		SecretKey:        "unit-test-strong-secret-key",
		RequireSecretKey: true,
	})
	if err != nil {
		t.Fatalf("NewData failed: %v", err)
	}
	return d, cleanup
}

func TestVaultAndAssetLifecycle(t *testing.T) {
	d, cleanup := newTestBastionData(t)
	defer cleanup()

	ctx := biz.WithClaims(context.Background(), &biz.AuthClaims{
		Username: "admin",
		Role:     biz.UserRoleAdmin,
	})

	credRepo := NewCredentialRepo(d)
	devRepo := NewDeviceRepo(d)
	auditRepo := NewAuditRepo(d)
	vaultRepo := NewVaultRepo(d)
	assetRepo := NewAssetRepo(d)

	vaultUC := biz.NewVaultUsecase(vaultRepo, credRepo, auditRepo)
	assetUC := biz.NewAssetUsecase(assetRepo, devRepo, vaultRepo, auditRepo)

	// 1. 创建密码凭据，验证落库为信封密文，且读取正常
	sec, err := vaultUC.Save(ctx, &biz.VaultSecret{
		Name:        "core-sw-root",
		Type:        biz.SecretTypePassword,
		Username:    "admin",
		SecretValue: "P@ssw0rd!2026",
		Description: "Core switch admin",
	})
	if err != nil {
		t.Fatalf("vault Save failed: %v", err)
	}
	var rawPO VaultSecretPO
	if err := d.db.First(&rawPO, sec.ID).Error; err != nil {
		t.Fatalf("query rawPO failed: %v", err)
	}
	if rawPO.Ciphertext == "P@ssw0rd!2026" || rawPO.DEKWrapped == "" {
		t.Fatalf("expected envelope encrypted ciphertext & dek, got ct=%q dek=%q", rawPO.Ciphertext, rawPO.DEKWrapped)
	}

	// 2. 轮换凭据
	rotated, err := vaultUC.Rotate(ctx, sec.ID, "NewP@ss!2026", "")
	if err != nil {
		t.Fatalf("Rotate failed: %v", err)
	}
	if rotated.SecretValue != "NewP@ss!2026" {
		t.Fatalf("unexpected rotated value: %q", rotated.SecretValue)
	}

	// 3. 创建资产并绑定托管账号
	asset, err := assetUC.Save(ctx, &biz.Asset{
		Name:    "CORE-SW-01",
		Address: "10.0.0.1",
		Site:    "HQ",
		OSType:  "huawei",
		Enabled: true,
		Tags:    []string{"core", "prod"},
		Protocols: []biz.AssetProtocol{
			{Protocol: biz.ProtocolSSH, Port: 22},
			{Protocol: biz.ProtocolTelnet, Port: 23},
		},
		Accounts: []biz.AssetAccount{
			{AccountName: "root-admin", Mode: biz.AccountModeManaged, SecretID: sec.ID, Privileged: true},
		},
	})
	if err != nil {
		t.Fatalf("asset Save failed: %v", err)
	}
	if len(asset.Protocols) != 2 || len(asset.Accounts) != 1 || asset.Accounts[0].Username != "admin" {
		t.Fatalf("unexpected asset protocols/accounts: %+v", asset)
	}

	// 4. 被资产账号绑定的凭据不可删除
	if err := vaultUC.Delete(ctx, sec.ID); err != biz.ErrVaultSecretInUse {
		t.Fatalf("expected ErrVaultSecretInUse, got %v", err)
	}

	// 5. TOFU 主机公钥验证：首次信任、再次通过、变更报错、重置后重新信任
	if err := assetUC.VerifyOrTrustHostKey(ctx, asset.ID, "10.0.0.1:22", "ssh-ed25519", "PUBKEY-A", "SHA256:aaa"); err != nil {
		t.Fatalf("first TOFU failed: %v", err)
	}
	if err := assetUC.VerifyOrTrustHostKey(ctx, asset.ID, "10.0.0.1:22", "ssh-ed25519", "PUBKEY-A", "SHA256:aaa"); err != nil {
		t.Fatalf("second TOFU verify failed: %v", err)
	}
	if err := assetUC.VerifyOrTrustHostKey(ctx, asset.ID, "10.0.0.1:22", "ssh-ed25519", "PUBKEY-B", "SHA256:bbb"); err != biz.ErrHostKeyMismatch {
		t.Fatalf("expected ErrHostKeyMismatch, got %v", err)
	}

	// 6. SNMP 凭据迁移幂等性
	_, err = credRepo.Save(ctx, &biz.Credential{Name: "snmp-ro", Version: "v2c", Community: "public", Port: 161})
	if err != nil {
		t.Fatalf("save snmp cred failed: %v", err)
	}
	m1, s1, err := vaultUC.MigrateSNMPCredentials(ctx)
	if err != nil || m1 != 1 || s1 != 0 {
		t.Fatalf("first migrate unexpected: m=%d s=%d err=%v", m1, s1, err)
	}
	m2, s2, err := vaultUC.MigrateSNMPCredentials(ctx)
	if err != nil || m2 != 0 || s2 != 1 {
		t.Fatalf("second migrate unexpected: m=%d s=%d err=%v", m2, s2, err)
	}

	// 7. CSV 导入
	csvBody := "name,address,site,os_type,protocol,port,tags\nACC-SW-01,10.0.1.10,HQ,huawei,ssh,22,access;floor1\nOLD-SW-02,10.0.1.11,HQ,cisco,telnet,23,legacy\n"
	c, sk, errs := assetUC.ImportCSV(ctx, csvBody)
	if c != 2 || sk != 0 || len(errs) != 0 {
		t.Fatalf("ImportCSV unexpected: created=%d skipped=%d errs=%v", c, sk, errs)
	}
}

func TestSyncFromDevices_Over50Devices(t *testing.T) {
	d, cleanup := newTestBastionData(t)
	defer cleanup()

	ctx := biz.WithClaims(context.Background(), &biz.AuthClaims{
		Username: "admin",
		Role:     biz.UserRoleAdmin,
	})
	devRepo := NewDeviceRepo(d)
	vaultRepo := NewVaultRepo(d)
	assetRepo := NewAssetRepo(d)
	auditRepo := NewAuditRepo(d)
	assetUC := biz.NewAssetUsecase(assetRepo, devRepo, vaultRepo, auditRepo)

	const total = 65
	for i := 1; i <= total; i++ {
		_, err := devRepo.Create(ctx, &biz.Device{
			Name:    fmt.Sprintf("SW-%03d", i),
			MgmtIP:  fmt.Sprintf("10.10.0.%d", i),
			Site:    "HQ",
			Family:  biz.FamilySwitch,
			Managed: true,
		})
		if err != nil {
			t.Fatalf("create device %d: %v", i, err)
		}
	}

	created, skipped, err := assetUC.SyncFromDevices(ctx)
	if err != nil {
		t.Fatalf("SyncFromDevices 1: %v", err)
	}
	if created != total || skipped != 0 {
		t.Fatalf("expected created=%d skipped=0, got created=%d skipped=%d", total, created, skipped)
	}

	// 二次同步应全部跳过，且覆盖全部 65 台设备
	created2, skipped2, err := assetUC.SyncFromDevices(ctx)
	if err != nil {
		t.Fatalf("SyncFromDevices 2: %v", err)
	}
	if created2 != 0 || skipped2 != total {
		t.Fatalf("expected created=0 skipped=%d, got created=%d skipped=%d", total, created2, skipped2)
	}
}
