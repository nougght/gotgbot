package gm

import (
	"context"
	"errors"
	"fmt"
	"gotgbot/config"
	"gotgbot/model"
	"gotgbot/service/conn"
	"log"
	"uuid"

	"github.com/jackc/pgx/v5"
	"golang.org/x/oauth2"
	googleProvider "golang.org/x/oauth2/google"
	"google.golang.org/api/gmail/v1"
	google "google.golang.org/api/oauth2/v2"
)

type (
	GmService struct {
		cfg         *config.Config
		psCreds     *PubSubCreds
		psClient    *PubSubClient
		notifier    Notifier
		authMap     map[string]*AuthDataWithUserID
		tokenMap    map[string]oauth2.TokenSource
		oauthConfig *oauth2.Config
		tempUID     uuid.UUID
		connService *conn.ConnService
	}

	Notifier interface {
		NewMessage(ctx context.Context, userID int64, message string) error
	}
	AuthDataWithUserID struct {
		AuthURLData
		UserID uuid.UUID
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

func NewGmService(cfg *config.Config, notifier Notifier, connService *conn.ConnService) *GmService {
	tempUID := uuid.MustParse("c2b8114e-7f19-4844-9677-577bd3f802d2")
	psCreds := &PubSubCreds{
		ProjectID:        cfg.GoogleProjectID,
		TopicName:        cfg.GooglePubSubTopicName,
		SubscriptionName: cfg.GooglePubSubSubscriptionName,
		ClientEmail:      cfg.GoogleServiceAccountClientEmail,
		PrivateKey:       cfg.GoogleServiceAccountPrivateKey,
		PrivateKeyID:     cfg.GoogleServiceAccountPrivateKeyID,
	}
	psClient := NewPubSubClient(psCreds)

	return &GmService{
		cfg:         cfg,
		psCreds:     psCreds,
		psClient:    psClient,
		notifier:    notifier,
		connService: connService,
		oauthConfig: &oauth2.Config{
			ClientID:     cfg.GoogleClientID,
			ClientSecret: cfg.GoogleClientSecret,
			RedirectURL:  cfg.GoogleRedirectURL,
			Endpoint:     googleProvider.Endpoint,
			Scopes:       GMScopes,
		},
		authMap:  make(map[string]*AuthDataWithUserID),
		tokenMap: make(map[string]oauth2.TokenSource),
		tempUID:  tempUID,
	}
}

func (s *GmService) Start(ctx context.Context) error {
	return s.psClient.RunReceiver(ctx, s.MsgHandler)
}

// gen auth url and store identification data
func (s *GmService) GetAuthURL(ctx context.Context, userID int64) (string, error) {
	uid := s.tempUID
	urlData, err := GetAuthURL(s.oauthConfig)
	if err != nil {
		log.Printf("Error getting auth url: %v", err)
		return "", err
	}
	s.authMap[urlData.State] = &AuthDataWithUserID{
		AuthURLData: *urlData,
		UserID:      uid,
	}
	return urlData.AuthURL, nil
}

func (s *GmService) ExchangeCode(ctx context.Context, code string, state string) (*oauth2.Token, *google.Userinfo, error) {
	token, err := HandleAuthCode(ctx, s.oauthConfig, code, s.authMap[state].Verifier)
	if err != nil {
		return nil, nil, err
	}

	info, err := s.GetUserInfoByToken(ctx, s.oauthConfig.TokenSource(ctx, token))
	if err != nil {
		return nil, nil, fmt.Errorf("failed to get user info: %w", err)
	}
	log.Printf("user info: %+v", info)

	s.tokenMap[info.Id] = s.oauthConfig.TokenSource(ctx, token)

	err = s.notifier.NewMessage(ctx, 0, fmt.Sprintf("Hello %s! Your email is %s", info.Name, info.Email))
	if err != nil {
		return nil, nil, fmt.Errorf("failed to notify user: %w", err)
	}

	return token, info, nil
}

func (s *GmService) MsgHandler(ctx context.Context, msg *model.GmNotificationData) error {
	err := s.notifier.NewMessage(ctx, 0, fmt.Sprintf("Получено новое сообщение\nEmail: %s\nHistoryID: %d", msg.EmailAddress, msg.HistoryId))
	if err != nil {
		return fmt.Errorf("failed to send notify msg: %w", err)
	}
	return nil
}

func (s *GmService) SaveCredsByTokenAndInfo(ctx context.Context, userID uuid.UUID, token *oauth2.Token, userInfo *google.Userinfo) error {
	// TODO: replace with real userID
	userID = s.tempUID
	conn, err := s.connService.GetUserConnByProviderAndAccountID(ctx, userID, model.ConnectionProviderGoogle, userInfo.Id)
	if errors.Is(err, pgx.ErrNoRows) {
		newConnID, err := s.connService.NewGMConnection(ctx, &model.NewOAuthConn{
			UserID:       userID,
			AccountID:    userInfo.Id,
			RefreshToken: []byte(token.RefreshToken),
			ExpiresAt:    token.Expiry,
			Scopes:       GMScopes,
			Parameters: map[string]any{
				"email": userInfo.Email,
				"name":  userInfo.Name,
			},
		})
		if err != nil {
			return fmt.Errorf("failed to create new session: %w", err)
		}
		log.Printf("created new connection: %s", newConnID)
	}
	if err != nil {
		return fmt.Errorf("failed to get user connection: %w", err)
	}

	err = s.connService.UpdateGMCreds(ctx, conn.ID, []byte(token.RefreshToken), token.Expiry, GMScopes)
	if err != nil {
		return fmt.Errorf("failed to update Google credentials: %w", err)
	}
	log.Printf("updated conn: %s", conn.ID)

	return nil
}

func (s *GmService) GetUserInfoByToken(ctx context.Context, tokenSource oauth2.TokenSource) (*google.Userinfo, error) {
	return s.getUserInfo(ctx, tokenSource)
}

func (s *GmService) resolveTokenSource(ctx context.Context, userID uuid.UUID, accountID string) (oauth2.TokenSource, error) {
	token, ok := s.tokenMap[accountID]
	if ok {
		return token, nil
	}
	log.Printf("no token for account in memory: %s", accountID)

	creds, err := s.connService.GetUserOauthCredsByProviderAndAccountID(ctx, userID, model.ConnectionProviderGoogle, accountID)
	if errors.Is(err, pgx.ErrNoRows) {
		log.Printf("not found oauth creds for user %s and account %s", userID, accountID)
		return nil, pgx.ErrNoRows
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get oauth creds: %w", err)
	}

	s.tokenMap[accountID] = s.oauthConfig.TokenSource(ctx, &oauth2.Token{
		RefreshToken: string(creds.RefreshToken),
	})

	return s.tokenMap[accountID], nil
}

func (s *GmService) GetUserInfo(ctx context.Context, accountID string) (*google.Userinfo, error) {
	token, err := s.resolveTokenSource(ctx, s.tempUID, accountID)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve token source: %w", err)
	}
	return s.getUserInfo(ctx, token)
}

func (s *GmService) getUserInfo(ctx context.Context, tokenSource oauth2.TokenSource) (*google.Userinfo, error) {
	var userInfo *google.Userinfo
	if tokenSource == nil {

	}
	err := DoWithGoogleConn(ctx, s.oauthConfig, tokenSource, func(ctx context.Context, ggl *google.Service) error {
		info, err := ggl.Userinfo.Get().Context(ctx).Do()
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

func (s *GmService) SubMsgs(ctx context.Context, accountID string) error {
	token, err := s.resolveTokenSource(ctx, s.tempUID, accountID)
	if err != nil {
		return fmt.Errorf("failed to resolve token source: %w", err)
	}

	err = DoWithGMConn(ctx, s.oauthConfig, token, func(ctx context.Context, gm *gmail.Service) error {
		response, err := gm.Users.Watch(
			"me",
			&gmail.WatchRequest{
				TopicName: s.psCreds.TopicFullName(),
			},
		).Context(ctx).Do()
		if err != nil {
			return fmt.Errorf("failed do gm users watch request: %w", err)
		}
		log.Printf("gm users watch request: %+v", response)
		return nil
	})
	if err != nil {
		return err
	}

	return nil
}
