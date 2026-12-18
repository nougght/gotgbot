package gm

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/oauth2"
	"google.golang.org/api/gmail/v1"
	google "google.golang.org/api/oauth2/v2"
	gopt "google.golang.org/api/option"
)

type (
	// AuthURLData is a data used for oauth user authorization.
	//
	// We need to store State and Verifier to process auth callback and identify user
	AuthURLData struct {
		AuthURL  string
		State    string
		Verifier string
	}
	AuthResult struct {
		Code  string
		State string
	}
)

var (
	ErrInvalidConfig = errors.New("invalid OAuth config")
)

func ValidateOAuthConfig(config *oauth2.Config) error {
	if strings.TrimSpace(config.ClientID) == "" || strings.TrimSpace(config.ClientSecret) == "" {
		return fmt.Errorf("%w: ClientID and ClientSecret must be not empty", ErrInvalidConfig)
	}
	if strings.TrimSpace(config.Endpoint.AuthURL) == "" {
		return fmt.Errorf("%w: Endpoint.AuthURL must be not empty", ErrInvalidConfig)
	}
	if len(config.Scopes) == 0 {
		return fmt.Errorf("%w: Scopes must be not empty", ErrInvalidConfig)
	}
	return nil
}

// generates OAuth URL with state and verifier
func GetAuthURL(oauthConfig *oauth2.Config) (*AuthURLData, error) {
	if err := ValidateOAuthConfig(oauthConfig); err != nil {
		return nil, err
	}

	data := AuthURLData{}
	data.State = oauth2.GenerateVerifier()
	data.Verifier = oauth2.GenerateVerifier()

	data.AuthURL = oauthConfig.AuthCodeURL(
		data.State,
		oauth2.AccessTypeOffline,
		oauth2.S256ChallengeOption(data.Verifier),
		oauth2.SetAuthURLParam("prompt", "consent"),
	)

	return &data, nil
}

// exchanges auth code to token
func HandleAuthCode(ctx context.Context, oauthConfig *oauth2.Config, code string, verifier string) (*oauth2.Token, error) {
	if err := ValidateOAuthConfig(oauthConfig); err != nil {
		return nil, err
	}

	token, err := oauthConfig.Exchange(
		ctx,
		code,
		oauth2.VerifierOption(verifier),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to exchange auth code: %w", err)
	}
	return token, nil
}

func DoWithGMConn(ctx context.Context,
	oauthConfig *oauth2.Config,
	tokenSource oauth2.TokenSource,
	fn func(ctx context.Context, gm *gmail.Service) error,
) error {
	svc, err := gmail.NewService(ctx, gopt.WithTokenSource(tokenSource))
	if err != nil {
		return fmt.Errorf("failed to create gmail service: %w", err)
	}
	return fn(ctx, svc)
}

func DoWithGoogleConn(ctx context.Context,
	oauthConfig *oauth2.Config,
	tokenSource oauth2.TokenSource,
	fn func(ctx context.Context, ggl *google.Service) error,
) error {
	svc, err := google.NewService(ctx, gopt.WithTokenSource(tokenSource))
	if err != nil {
		return fmt.Errorf("failed to create gmail service: %w", err)
	}
	return fn(ctx, svc)
}
