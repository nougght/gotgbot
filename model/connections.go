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
		AuthType         OAuthType   `db:"auth_type"`
		EncryptedPayload []byte      `db:"encrypted_payload"`
		Version          int64       `db:"version"`
		CreatedAt        time.Time   `db:"created_at"`
		UpdatedAt        time.Time   `db:"updated_at"`
		Payload          interface{} `db:"-"`
	}

	// Credentials for different auth types
	OAuthCredentials struct {
		RefreshToken string    `json:"refresh_token"`
		ExpiresAt    time.Time `json:"expires_at"`
		TokenType    string    `json:"token_type"`
		Scopes       []string  `json:"scopes"`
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
	OAuthType          string
)

const (
	ConnectionProviderGoogle   ConnectionProvider = "google"
	ConnectionProviderTelegram ConnectionProvider = "telegram"

	OAuthTypeOAuth2    OAuthType = "oauth2"
	OAuthTypeBasicAuth OAuthType = "basic_auth"
	OAuthTypeSession   OAuthType = "session"
)
