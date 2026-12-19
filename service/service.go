package service

import (
	"gotgbot/config"
	"gotgbot/model"
	"gotgbot/repository"
	"gotgbot/service/conn"
	"gotgbot/service/encryption"
)

type (
	Services struct {
		EncService  *encryption.EncryptionService
		ConnService *conn.ConnService
	}
)

func New(cfg *config.Config, repo *repository.Repository, keyManager model.KeyManager) *Services {
	encService := encryption.NewEncryptionService(cfg, keyManager)
	connService := conn.NewConnService(cfg, repo.ConnectionRepo, encService)
	return &Services{
		EncService:  encService,
		ConnService: connService,
	}
}
