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
	"gotgbot/service"
	"gotgbot/service/encryption"
	"gotgbot/usrbot"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
	"uuid"

	"gotgbot/bot"
	"gotgbot/config"

	"github.com/gin-gonic/gin"
)

//go:embed repository/migrations/*.sql
var embedMigrations embed.FS

func main() {
	cfg, err := config.ReadConfig()
	if err != nil {
		log.Fatalf("failed to read config: %s", err.Error())
	}

	db, err := database.ConnectAndMigrate(context.Background(), &cfg.Postgres, embedMigrations)
	if err != nil {
		log.Fatalf("db connect failed: %s", err.Error())
	}

	repo := repository.NewRepository(db, cfg)
	keyManager := encryption.NewKeyManager(cfg, repo.KeysRepo, func(ctx context.Context, externalRef string) ([]byte, error) {
		if externalRef == cfg.MasterKeyRef {
			return []byte(cfg.MasterKey), nil
		}
		return nil, fmt.Errorf("unknown external key ref: %s", externalRef)
	})
	services := service.New(cfg, repo, keyManager)

	bot, err := bot.NewTgBot(cfg, repo)
	if err != nil {
		log.Fatal(err.Error())
	}

	rootCtx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	err = services.EncService.Start(rootCtx)
	if err != nil {
		log.Fatalf("failed to start encryption service: %s", err.Error())
	}
	gmService := gm.NewGmService(cfg, bot, services.ConnService)
	err = gmService.Start(rootCtx)
	if err != nil {
		log.Fatalf("failed to start gm service: %s", err.Error())
	}

	bot.SetGmAuthHandler(gmService.GetAuthURL)
	bot.SetGetConnsHandler(services.ConnService.GetUserConnsByProvider)
	bot.SetGmInfoHandler(gmService.GetUserInfo)
	bot.SetGmSubHandler(gmService.SubMsgs)

	err = bot.Start(rootCtx)

	if err != nil {
		log.Fatal(err.Error())
	}

	handler := handler2.NewOauthHandler(func(ctx context.Context, data model.OAuthCallback) error {
		if data.Error != "" {
			return errors.New(data.Error)
		}
		token, info, err := gmService.ExchangeCode(ctx, data.Code, data.State)
		err = gmService.SaveCredsByTokenAndInfo(ctx, uuid.Nil(), token, info)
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

	usr, err := usrbot.NewUsrBot(rootCtx, cfg, bot, repo, services)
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
