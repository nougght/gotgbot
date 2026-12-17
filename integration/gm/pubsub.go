package gm

import (
	"context"
	"encoding/json"
	"fmt"
	"gotgbot/model"

	"cloud.google.com/go/pubsub/v2"
	"golang.org/x/oauth2/jwt"
	"google.golang.org/api/option"
)

type (
	PubSubCreds struct {
		ProjectID        string
		TopicName        string
		SubscriptionName string

		ClientEmail  string
		PrivateKeyID string
		PrivateKey   string
	}

	PubSubClient struct {
		Creds  *PubSubCreds
		client *pubsub.Client
	}
)

var (
	PubSubScopes = []string{
		"https://www.googleapis.com/auth/pubsub",
	}
)

func (c *PubSubCreds) CreateJWTConfig() *jwt.Config {
	return &jwt.Config{
		Email:        c.ClientEmail,
		PrivateKey:   []byte(c.PrivateKey),
		PrivateKeyID: c.PrivateKeyID,
		Scopes:       PubSubScopes,
		TokenURL:     "https://oauth2.googleapis.com/token",
	}
}

func (c *PubSubCreds) TopicFullName() string {
	return fmt.Sprintf(
		"projects/%s/topics/%s",
		c.ProjectID,
		c.TopicName,
	)
}

func (c *PubSubCreds) SubscriptionFullName() string {
	return fmt.Sprintf(
		"projects/%s/subscriptions/%s",
		c.ProjectID,
		c.SubscriptionName,
	)
}

func (c *PubSubClient) Run(ctx context.Context) error {
	client, err := pubsub.NewClient(ctx,
		c.Creds.ProjectID,
		option.WithTokenSource(c.Creds.CreateJWTConfig().TokenSource(ctx)))
	if err != nil {
		return fmt.Errorf("failed to create pubsub client: %w", err)
	}
	c.client = client

	sub := c.client.Subscriber(c.Creds.TopicName)
	go func() {
		err := sub.Receive(ctx, func(ctx context.Context, msg *pubsub.Message) {
			var data model.GmNotificationData
			err := json.Unmarshal(msg.Data, &data)
			if err != nil {
				fmt.Printf("failed to unmarshal pubsub message: %v\n", err)
				msg.Nack()
				return
			}
			fmt.Printf("Received pubsub message: %+v\n", data)
			msg.Ack()
		})
		if err != nil {
			fmt.Printf("failed to receive pubsub message: %v\n", err)
		}
	}()

	return nil
}
