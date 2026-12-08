package gm

import (
	"context"
	"fmt"
	"gotgbot/config"
	"log"

	"golang.org/x/oauth2"
	googleProvider "golang.org/x/oauth2/google"
	"google.golang.org/api/gmail/v1"
	google "google.golang.org/api/oauth2/v2"
)

type (
	GmService struct {
		cfg         *config.Config
		notifier    Notifier
		authMap     map[string]*AuthDataWithUserID
		tokenMap    map[int64]oauth2.TokenSource
		oauthConfig *oauth2.Config
	}

	Notifier interface {
		NewMessage(ctx context.Context, userID int64, message string) error
	}
	AuthDataWithUserID struct {
		AuthURLData
		UserID int64
	}
)

var (
	GMScopes = []string{
		// gmail manage scopes
		gmail.GmailComposeScope,
		gmail.GmailModifyScope,
		// basic info scopes
		google.OpenIDScope,
		google.UserinfoEmailScope,
	}
)

func NewGmService(cfg *config.Config, notifier Notifier) *GmService {
	return &GmService{
		cfg:      cfg,
		notifier: notifier,
		oauthConfig: &oauth2.Config{
			ClientID:     cfg.GoogleClientID,
			ClientSecret: cfg.GoogleClientSecret,
			RedirectURL:  cfg.GoogleRedirectURL,
			Endpoint:     googleProvider.Endpoint,
			Scopes:       GMScopes,
		},
		authMap:  make(map[string]*AuthDataWithUserID),
		tokenMap: make(map[int64]oauth2.TokenSource),
	}
}

// gen auth url and store identification data
func (s *GmService) GetAuthURL(ctx context.Context, userID int64) (string, error) {
	urlData, err := GetAuthURL(s.oauthConfig)
	if err != nil {
		log.Printf("Error getting auth url: %v", err)
		return "", err
	}
	s.authMap[urlData.State] = &AuthDataWithUserID{
		AuthURLData: *urlData,
		UserID:      userID,
	}
	return urlData.AuthURL, nil
}

func (s *GmService) ExchangeCode(ctx context.Context, code string, state string) (*oauth2.Token, error) {
	token, err := HandleAuthCode(ctx, s.oauthConfig, code, s.authMap[state].Verifier)
	if err != nil {
		return nil, err
	}
	s.tokenMap[s.authMap[state].UserID] = s.oauthConfig.TokenSource(ctx, token)

	info, err := s.GetUserInfo(ctx, s.authMap[state].UserID)
	if err != nil {
		return nil, fmt.Errorf("failed to get user info: %w", err)
	}
	log.Printf("user info: %+v", info)

	err = s.notifier.NewMessage(ctx, s.authMap[state].UserID, fmt.Sprintf("Hello %s! Your email is %s", info.Name, info.Email))
	if err != nil {
		return nil, fmt.Errorf("failed to notify user: %w", err)
	}

	return token, nil
}

func (s *GmService) GetUserInfo(ctx context.Context, userID int64) (*google.Userinfo, error) {
	var userInfo *google.Userinfo
	err := DoWithGoogleConn(ctx, s.oauthConfig, s.tokenMap[userID], func(ctx context.Context, ggl *google.Service) error {
		info, err := ggl.Userinfo.Get().Do()
		if err != nil {
			return fmt.Errorf("failed to get user info: %w", err)
		}
		userInfo = info
		return nil
	})
	if err != nil {
		return nil, err
	}

	return userInfo, nil
}
