package main

import (
	"context"
	"embed"
	"errors"
	"fmt"
	handler2 "gotgbot/handler"
	"gotgbot/integration/gm"
	"gotgbot/model"
	"gotgbot/repository"
	database "gotgbot/repository/db"
	"gotgbot/usrbot"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"gotgbot/bot"
	"gotgbot/config"

	"github.com/gin-gonic/gin"
)

//go:embed repository/migrations/*.sql
var embedMigrations embed.FS

func main() {
	config, err := config.ReadConfig()
	if err != nil {
		log.Fatalf("failed to read config: %s", err.Error())
	}

	db, err := database.ConnectAndMigrate(context.Background(), &config.Postgres, embedMigrations)
	if err != nil {
		log.Fatalf("db connect failed: %s", err.Error())
	}

	repo := repository.NewRepository(db, config)

	bot, err := bot.NewTgBot(config, repo)
	if err != nil {
		log.Fatal(err.Error())
	}

	rootCtx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	gmService := gm.NewGmService(config, bot)

	bot.SetGmAuthHandler(gmService.GetAuthURL)

	err = bot.Start(rootCtx)

	if err != nil {
		log.Fatal(err.Error())
	}

	handler := handler2.NewOauthHandler(func(ctx context.Context, data model.OAuthCallback) error {
		if data.Error != "" {
			return errors.New(data.Error)
		}
		_, err := gmService.ExchangeCode(ctx, data.Code, data.State)
		return err
	})
	r := gin.New()
	handler.RegisterRoutes(r.Group(""))

	server := http.Server{
		Addr:    fmt.Sprintf(":%d", 8901),
		Handler: r.Handler(),
	}

	go func() {
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("listen: %s\n", err)
		}
	}()

	time.Sleep(time.Second)
	//bot.SendMessage(context.Background(), "привет \ndlfkjdk", 347)

	usr, err := usrbot.NewUsrBot(rootCtx, config, bot, repo)
	if err != nil {
		log.Fatalf("usrbot init failed: %s", err.Error())
	}

	bot.SetProvider(usr)

	err = usr.Start(rootCtx)
	if err != nil {
		if errors.Is(err, context.Canceled) && rootCtx.Err() == context.Canceled {
			fmt.Println("\rClosed")
			os.Exit(0)
		}
		_, _ = fmt.Fprintf(os.Stderr, "Error: %+v\n", err)
		os.Exit(1)
	}
}
