package model

import (
	"time"
	"uuid"
)

type (
	Connection struct {
		ID                uuid.UUID          `db:"id"`
		UserID            uuid.UUID          `db:"user_id"`
		Provider          ConnectionProvider `db:"provider"`
		ExternalAccountID string             `db:"external_account_id"`

		Credentials *Credentials `db:"-"`

		DisplayName string                 `db:"display_name"`
		Metadata    map[string]interface{} `db:"metadata"`

		CreatedAt time.Time `db:"created_at"`
	}

	Credentials struct {
		ConnectionID     uuid.UUID   `db:"connection_id"`
		KeyID            uuid.UUID   `db:"key_id"`
		AuthType         AuthType    `db:"auth_type"`
		EncryptedPayload []byte      `db:"encrypted_payload"`
		Version          int64       `db:"version"`
		CreatedAt        time.Time   `db:"created_at"`
		UpdatedAt        time.Time   `db:"updated_at"`
		Payload          interface{} `db:"-"`
	}

	// Credentials for different auth types
	OAuthCredentials struct {
		RefreshToken []byte    `json:"refresh_token"`
		ExpiresAt    time.Time `json:"expires_at"`
		TokenType    string    `json:"token_type"`
		Scopes       []string  `json:"scopes"`
	}

	NewOAuthConn struct {
		UserID       uuid.UUID
		AccountID    string
		RefreshToken []byte
		ExpiresAt    time.Time
		Scopes       []string
		Parameters   map[string]any
	}

	TelegramCredentials struct {
		Session []byte `json:"session"`
	}

	BasicAuthCredentials struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}

	S3Credentials struct {
		AccessKeyID     string `json:"access_key_id"`
		SecretAccessKey string `json:"secret_access_key"`
		SessionToken    string `json:"session_token"`
	}

	ConnectionProvider string
	AuthType           string
)

const (
	ConnectionProviderGoogle   ConnectionProvider = "google"
	ConnectionProviderTelegram ConnectionProvider = "telegram"

	AuthTypeOAuth2    AuthType = "oauth2"
	AuthTypeBasicAuth AuthType = "basic_auth"
	AuthTypeSession   AuthType = "session"
)

var (
	TempUID        = uuid.MustParse("c2b8114e-7f19-4844-9677-577bd3f802d2")
	TempTGID int64 = 1393510348
)
