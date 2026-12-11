package service

import (
	"gotgbot/config"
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

func New(cfg *config.Config, repo *repository.Repository) *Services {
	encService := encryption.NewEncryptionService(cfg, repo.KeysRepo)
	connService := conn.NewConnService(cfg, repo.ConnectionRepo, encService)
	return &Services{
		EncService:  encService,
		ConnService: connService,
	}
}
