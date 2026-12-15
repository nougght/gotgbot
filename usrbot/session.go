package usrbot

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sync"
	"uuid"

	"github.com/gotd/td/session"
	"github.com/gotd/td/tg"
	"github.com/jackc/pgx/v5"
)

type (
	SessionStorage struct {
		userID       uuid.UUID
		connectionID uuid.UUID
		repo         SessionRepo
		userProvider UserProvider
		dataTemp     []byte
		mu           sync.Mutex
	}
	SessionRepo interface {
		GetSessionByConnID(ctx context.Context, connID uuid.UUID) (res []byte, err error)
		StoreSession(ctx context.Context, connID uuid.UUID, data []byte) error
		NewSession(ctx context.Context, userID uuid.UUID, accountID int64, data []byte) (uuid.UUID, error)
	}
	UserProvider interface {
		Self(ctx context.Context) (*tg.User, error)
	}
)

// provide uuid.Nil() as connectionID to create new session for user
func NewSessionStorage(userID uuid.UUID, connectionID uuid.UUID, sessionRepo SessionRepo) *SessionStorage {
	return &SessionStorage{
		userID:       userID,
		connectionID: connectionID,
		repo:         sessionRepo,
	}
}

func (s *SessionStorage) SetUserProvider(provider UserProvider) {
	s.userProvider = provider
}

func (s *SessionStorage) LoadSession(ctx context.Context) (res []byte, err error) {
	if s.connectionID == uuid.Nil() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if len(s.dataTemp) > 0 {
			return s.dataTemp, nil
		}
		return nil, session.ErrNotFound
	}

	res, err = s.repo.GetSessionByConnID(ctx, s.connectionID)
	if errors.Is(err, pgx.ErrNoRows) {
		log.Printf("not found session")
		return nil, session.ErrNotFound
	}
	if err != nil {
		log.Printf("failed to load session: %s", err.Error())
		return nil, session.ErrNotFound
	}
	//log.Printf("loaded  session: %s", res)
	return res, nil
}

func (s *SessionStorage) StoreSession(ctx context.Context, data []byte) error {
	var (
		err    error
		user   *tg.User
		connID uuid.UUID
	)
	defer func() {
		if err != nil {
			log.Printf("store session error: %v", err)
		}
	}()
	// if its first session for user, create new session
	if s.connectionID == uuid.Nil() {
		user, err = s.userProvider.Self(ctx)
		if err != nil {
			log.Printf("failed to get user for store session: %s", err.Error())
			// temporary store data in memory
			s.mu.Lock()
			s.dataTemp = data
			s.mu.Unlock()
			return nil
		}
		connID, err = s.repo.NewSession(ctx, s.userID, user.ID, data)
		if err != nil {
			return fmt.Errorf("failed to create new session: %w", err)
		}
		s.connectionID = connID
	}

	if err = s.repo.StoreSession(ctx, s.connectionID, data); err != nil {
		log.Printf("failed to store session: %v", err)
		return fmt.Errorf("failed to store session: %w", err)
	}

	return nil
}
