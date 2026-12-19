package handler

import (
	"context"
	"gotgbot/model"
	"log"

	"github.com/gin-gonic/gin"
)

type Handler struct {
	callbackHandleFunc func(ctx context.Context, data model.OAuthCallback) error
}

func NewOauthHandler(callbackHandleFunc func(ctx context.Context, data model.OAuthCallback) error) *Handler {
	return &Handler{
		callbackHandleFunc: callbackHandleFunc,
	}
}

func (h *Handler) RegisterRoutes(r *gin.RouterGroup) {
	r.GET("/oauth/google/callback", h.GoogleCallback)
}

func (h *Handler) GoogleCallback(c *gin.Context) {
	var callbackData model.OAuthCallback
	if err := c.ShouldBindQuery(&callbackData); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}

	c.JSON(200, gin.H{})
	err := h.callbackHandleFunc(context.Background(), callbackData)
	if err != nil {
		log.Printf("handle /oauth/google/callback: %v", err)
	}
}
