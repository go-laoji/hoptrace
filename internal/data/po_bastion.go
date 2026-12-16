package data

import (
	"time"
)

// VaultSecretPO 堡垒机保险库凭据持久化模型(信封加密落库)。
type VaultSecretPO struct {
	ID             uint   `gorm:"primaryKey"`
	Name           string `gorm:"size:128;uniqueIndex;not null"`
	Type           string `gorm:"size:32;index;not null"` // password / ssh_key / snmp
	Username       string `gorm:"size:128"`
	Ciphertext     string `gorm:"type:text"`
	DEKWrapped     string `gorm:"type:text"`
	PassCiphertext string `gorm:"type:text"`
	PassDEKWrapped string `gorm:"type:text"`
	KeyVersion     int    `gorm:"default:1"`
	Description    string `gorm:"size:512"`
	SourceCredID   uint   `gorm:"index"`
	CreatedBy      string `gorm:"size:64"`
	RotatedAt      *time.Time
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

func (VaultSecretPO) TableName() string { return "secrets" }

// AssetPO 堡垒机受管资产持久化模型。
type AssetPO struct {
	ID          uint   `gorm:"primaryKey"`
	Name        string `gorm:"size:128;index;not null"`
	Address     string `gorm:"size:128;index;not null"`
	Site        string `gorm:"size:64;index"`
	OSType      string `gorm:"size:32;index"`
	Vendor      string `gorm:"size:64"`
	TagsJSON    string `gorm:"type:text"`
	DeviceID    uint   `gorm:"index"`
	AgentID     uint   `gorm:"index"`
	Enabled     bool   `gorm:"default:true"`
	Description string `gorm:"size:512"`
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

func (AssetPO) TableName() string { return "assets" }

// AssetProtocolPO 资产开放协议配置。
type AssetProtocolPO struct {
	ID         uint   `gorm:"primaryKey"`
	AssetID    uint   `gorm:"index;not null"`
	Protocol   string `gorm:"size:32;index;not null"` // ssh / telnet / sftp / rdp / vnc
	Port       int    `gorm:"not null"`
	ParamsJSON string `gorm:"type:text"`
}

func (AssetProtocolPO) TableName() string { return "asset_protocols" }

// AssetAccountPO 资产登录账号与凭据绑定。
type AssetAccountPO struct {
	ID          uint   `gorm:"primaryKey"`
	AssetID     uint   `gorm:"index;not null"`
	AccountName string `gorm:"size:128;not null"`
	Username    string `gorm:"size:128"`
	Mode        string `gorm:"size:32;not null"` // managed / manual
	SecretID    uint   `gorm:"index"`
	Privileged  bool   `gorm:"default:false"`
}

func (AssetAccountPO) TableName() string { return "asset_accounts" }

// SSHKnownHostPO SSH 主机公钥 TOFU 信任记录。
type SSHKnownHostPO struct {
	ID          uint   `gorm:"primaryKey"`
	AssetID     uint   `gorm:"index;not null"`
	HostPort    string `gorm:"size:128;index;not null"`
	KeyType     string `gorm:"size:64;not null"`
	PublicKey   string `gorm:"type:text;not null"`
	Fingerprint string `gorm:"size:128;not null"`
	FirstSeenAt time.Time
	LastSeenAt  time.Time
}

func (SSHKnownHostPO) TableName() string { return "ssh_known_hosts" }

// BastionSessionPO 堡垒机终端会话与录像审计持久化模型。
type BastionSessionPO struct {
	ID              string `gorm:"primaryKey;size:64"`
	Username        string `gorm:"size:64;index;not null"`
	Role            string `gorm:"size:32"`
	AssetID         uint   `gorm:"index;not null"`
	AssetName       string `gorm:"size:128"`
	AssetAddress    string `gorm:"size:128"`
	AccountName     string `gorm:"size:128"`
	RemoteUsername  string `gorm:"size:128"`
	Protocol        string `gorm:"size:32;index;not null"`
	Port            int
	ClientIP        string `gorm:"size:64"`
	Status          string `gorm:"size:32;index;not null"`
	CloseReason     string `gorm:"size:512"`
	RecordingPath   string `gorm:"size:512"`
	RecordingSize   int64
	RecordingSHA256 string `gorm:"size:128"`
	StartedAt       time.Time `gorm:"index"`
	EndedAt         *time.Time
}

func (BastionSessionPO) TableName() string { return "sessions" }
