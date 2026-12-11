package repository

import (
	"gotgbot/config"
	database "gotgbot/repository/db"
)

type Repository struct {
	ConnectionRepo *ConnectionRepo
	MessagesRepo   *MessagesRepo
	KeysRepo       *KeysRepo
}

func NewRepository(db database.DB, cfg *config.Config) *Repository {
	return &Repository{
		ConnectionRepo: NewConnectionRepo(db, cfg),
		MessagesRepo:   NewMessagesRepo(db),
		KeysRepo:       NewKeysRepo(db, cfg),
	}
}
