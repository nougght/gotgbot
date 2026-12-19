package config

import (
	"encoding/pem"
	"fmt"
	database "gotgbot/repository/db"
	"gotgbot/util"
	"log"
	"strings"

	env "github.com/caarlos0/env/v11"
	"github.com/joho/godotenv"
)

type Config struct {
	AppID    int    `env:"APP_ID,required"`
	AppHash  string `env:"APP_HASH,required"`
	Phone    string `env:"PHONE,required"`
	BotToken string `env:"BOT_TOKEN,required"`

	// for google oauth2
	GoogleClientID     string `env:"GOOGLE_CLIENT_ID,required"`
	GoogleClientSecret string `env:"GOOGLE_CLIENT_SECRET,required"`
	GoogleRedirectURL  string `env:"GOOGLE_REDIRECT_URL,required"`

	// for google pubsub access
	GoogleProjectID                  string `env:"GOOGLE_PROJECT_ID,required"`
	GooglePubSubTopicName            string `env:"GOOGLE_PUBSUB_TOPIC_NAME,required"`
	GooglePubSubSubscriptionName     string `env:"GOOGLE_PUBSUB_SUBSCRIPTION_NAME,required"`
	GoogleServiceAccountClientEmail  string `env:"GOOGLE_SERVICE_ACCOUNT_CLIENT_EMAIL,required"`
	GoogleServiceAccountPrivateKeyID string `env:"GOOGLE_SERVICE_ACCOUNT_PRIVATE_KEY_ID,required"`
	GoogleServiceAccountPrivateKey   string `env:"GOOGLE_SERVICE_ACCOUNT_PRIVATE_KEY,required"`

	MasterKey    string `env:"MASTER_KEY_64,required"`
	MasterKeyRef string `env:"MASTER_KEY_REF,required"`
	Postgres     database.PostgresConfig
}

func ReadConfig() (*Config, error) {
	err := godotenv.Load(".env")
	if err != nil {
		log.Println(err.Error())
	}

	cfg, err := env.ParseAs[Config]()
	if err != nil {
		return nil, err
	}

	raw, err := util.DecodeBytesStr(cfg.MasterKey)
	if err != nil {
		panic(fmt.Errorf("failed to decode master key: %w", err))
	}
	cfg.MasterKey = string(raw)

	cfg.GoogleServiceAccountPrivateKey = strings.ReplaceAll(
		cfg.GoogleServiceAccountPrivateKey, `\n`, "\n",
	)

	block, _ := pem.Decode([]byte(cfg.GoogleServiceAccountPrivateKey))
	if block == nil {
		return nil, fmt.Errorf("invalid private key PEM")
	}
	return &cfg, nil
}
