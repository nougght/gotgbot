package bot

import (
	"context"
	"fmt"
	"gotgbot/model"
	"gotgbot/repository"
	"gotgbot/templates"
	"log"
	"strconv"
	"strings"
	"sync"
	"uuid"

	"gotgbot/config"

	"github.com/gotd/td/tg"
	"github.com/mymmrac/telego"
	th "github.com/mymmrac/telego/telegohandler"
	tu "github.com/mymmrac/telego/telegoutil"
	google "google.golang.org/api/oauth2/v2"
)

type (
	TgBot struct {
		config          *config.Config
		bot             *telego.Bot
		repo            *repository.Repository
		wg              *sync.WaitGroup
		handler         *th.BotHandler
		provider        Provider
		gmAuthHandler   func(ctx context.Context, userID int64) (string, error)
		getConnsHandler func(ctx context.Context, userID uuid.UUID, provider model.ConnectionProvider) (creds []*model.Connection, err error)
		gmInfoHandler   func(ctx context.Context, accoutnID string) (*google.Userinfo, error)
		gmSubHandler    func(ctx context.Context, accountID string) error
	}
	Provider interface {
		ListUserMsgs(ctx context.Context, userID, limit, offset int64) ([]*model.Message, error)
		FindUserByID(ctx context.Context, id int64) (*tg.User, error)
	}
)

// TODO: add tgID -> userID mapping

const (
	MsgKeyListMessages = "key_list_messsages"
)

func NewTgBot(cfg *config.Config, repo *repository.Repository) (*TgBot, error) {
	bot, err := telego.NewBot(cfg.BotToken, telego.WithDefaultDebugLogger())
	if err != nil {
		fmt.Errorf("failed to init new tg bot: %w", err)
	}

	return &TgBot{
		config: cfg,
		bot:    bot,
		repo:   repo,
		wg:     &sync.WaitGroup{},
	}, nil
}
func (b *TgBot) SetProvider(provider Provider) {
	b.provider = provider
}
func (b *TgBot) SetGmAuthHandler(handler func(ctx context.Context, userID int64) (string, error)) {
	b.gmAuthHandler = handler
}
func (b *TgBot) SetGetConnsHandler(handler func(ctx context.Context, userID uuid.UUID, provider model.ConnectionProvider) (creds []*model.Connection, err error)) {
	b.getConnsHandler = handler
}
func (b *TgBot) SetGmInfoHandler(handler func(ctx context.Context, accountID string) (*google.Userinfo, error)) {
	b.gmInfoHandler = handler
}
func (b *TgBot) SetGmSubHandler(handler func(ctx context.Context, accountID string) error) {
	b.gmSubHandler = handler
}

func (b *TgBot) Start(ctx context.Context) error {
	updates, _ := b.bot.UpdatesViaLongPolling(ctx, nil)

	//bh.HandleMessage(handleAnyText, th.AnyMessageWithText())\
	b.handler = b.initHandlers(updates)
	if err := b.runHandler(ctx); err != nil {
		return fmt.Errorf("failed to run updater: %w", err)
	}

	return nil
}

func parsePageData(data string) (msgKey string, userID int64, page int) {
	parts := strings.Split(data, ":")
	if len(parts) != 4 {
		return
	}
	userID, err := strconv.ParseInt(parts[2], 0, 64)
	if err != nil {
		return
	}
	page, err = strconv.Atoi(parts[3])
	if err != nil {
		return
	}

	return parts[0], userID, page
}

func (b *TgBot) initHandlers(updates <-chan telego.Update) (bh *th.BotHandler) {
	bh, err := th.NewBotHandler(b.bot, updates)
	if err != nil {
		fmt.Errorf("failed to init new bot handler: %w", err)
	}

	bh.Handle(b.handleChatsCommand, th.CommandEqual("chats"))
	bh.Handle(b.handleIntegrationsCommand, th.CommandEqual("integrations"))

	// порядок важен: побеждает первый подошедший хендлер
	bh.HandleMessage(b.handleUsersShared, func(_ context.Context, u telego.Update) bool {
		return u.Message != nil && u.Message.UsersShared != nil
	})

	bh.HandleCallbackQuery(func(ctx *th.Context, q telego.CallbackQuery) error {
		return ctx.Bot().AnswerCallbackQuery(ctx, tu.CallbackQuery(q.ID).WithText("Недоступно"))
	}, th.CallbackDataPrefix("noop"))

	bh.HandleCallbackQuery(func(ctx *th.Context, q telego.CallbackQuery) error {
		switch m := q.Message.(type) {
		case *telego.Message:
			_, userID, page := parsePageData(q.Data)
			err := b.updateListMessagesMessage(ctx, m, userID, page)
			if err != nil {
				log.Printf("failed to update msg: %s", err.Error())
			}
		}
		return ctx.Bot().AnswerCallbackQuery(ctx, tu.CallbackQuery(q.ID))
	}, th.CallbackDataPrefix("page"))

	bh.HandleCallbackQuery(func(ctx *th.Context, q telego.CallbackQuery) error {
		b.handleGmCallback(ctx, q)
		return ctx.Bot().AnswerCallbackQuery(ctx, tu.CallbackQuery(q.ID).WithText("Недоступно"))
	}, th.CallbackDataPrefix("gm"))
	bh.HandleCallbackQuery(func(ctx *th.Context, q telego.CallbackQuery) error {
		b.handleGmSubCallback(ctx, q)
		return ctx.Bot().AnswerCallbackQuery(ctx, tu.CallbackQuery(q.ID).WithText("Недоступно"))
	}, th.CallbackDataPrefix("subGm"))

	bh.HandleCallbackQuery(func(ctx *th.Context, q telego.CallbackQuery) error {
		b.handleGmAuth(ctx, q.From.ID)
		return ctx.Bot().AnswerCallbackQuery(ctx, tu.CallbackQuery(q.ID))
	}, th.CallbackDataPrefix("authGm"))
	return bh
}

func (b *TgBot) handleChatsCommand(ctx *th.Context, update telego.Update) error {
	log.Printf("handle /chats")
	_, err := b.bot.SendMessage(ctx, b.makeChatsMessage(ctx, update.Message.Chat.ID))
	if err != nil {
		log.Printf("failed to send message: %s", err.Error())
	}
	return nil
}

func (b *TgBot) handleIntegrationsCommand(ctx *th.Context, update telego.Update) error {
	log.Printf("handle /integrations")
	_, err := b.bot.SendMessage(ctx, b.makeIntegrationsMessage(ctx, update.Message.Chat.ID))
	if err != nil {
		log.Printf("failed to send message: %s", err.Error())
	}
	return nil
}

func (b *TgBot) NewMessage(ctx context.Context, userID int64, text string) error {
	// TODO: replace with real userID
	userID = model.TempTGID
	_, err := b.bot.SendMessage(ctx, tu.Message(
		tu.ID(userID),
		text,
	).WithParseMode(telego.ModeHTML))
	if err != nil {
		log.Printf("failed to send message: %s", err.Error())
	}
	return nil
}

func (b *TgBot) StartAndWait(ctx context.Context) error {
	if err := b.Start(ctx); err != nil {
		return err
	}
	b.wg.Wait()
	return nil
}

func (b *TgBot) runHandler(ctx context.Context) error {
	b.wg.Add(1)
	go func() {
		b.handler.Start()
		defer b.handler.Stop()
	}()
	return nil
}

func (b *TgBot) handleUsersShared(ctx *th.Context, message telego.Message) error {
	if len(message.UsersShared.Users) > 0 {
		u := message.UsersShared.Users[0]
		msg, err := b.makeListMessagesMessage(ctx, message.Chat.ID, u.UserID)
		if err != nil {
			log.Printf("failed to make list messages message: %s", err.Error())
			return nil
		}
		_, err = b.bot.SendMessage(ctx, msg)
		if err != nil {
			log.Printf("failed to send message: %s", err.Error())
		}
	}
	return nil
}

func (b *TgBot) handleGmCallback(ctx *th.Context, q telego.CallbackQuery) error {
	dataParts := strings.Split(q.Data, ":")
	if len(dataParts) == 2 {
		accountID := dataParts[1]
		info, err := b.gmInfoHandler(ctx, accountID)

		message := tu.Message(
			tu.ID(q.From.ID),
			"",
		)

		if err != nil {
			message.Text = fmt.Sprintf("failed to get user info: %s", err.Error())
		} else {
			message.Text = fmt.Sprintf("User info:\nID: %s\nEmail: %s\nName: %s", info.Id, info.Email, info.Name)
		}

		if info != nil {
			subBtn := tu.InlineKeyboardButton("Подписаться на сообщения").
				WithCallbackData(fmt.Sprintf("subGm:%s", accountID))

			message = message.WithReplyMarkup(tu.InlineKeyboard(
				tu.InlineKeyboardRow(
					subBtn,
				),
			))
		}

		_, err = b.bot.SendMessage(ctx, message)
		if err != nil {
			log.Printf("failed to send gm auth message: %s", err.Error())
			return err
		}

		if info == nil {
			err = b.handleGmAuth(ctx, q.From.ID)
			if err != nil {
				log.Printf("failed to handle gm auth: %s", err.Error())
			}
		}
		return nil
	}

	conns, err := b.getConnsHandler(ctx, model.TempUID, model.ConnectionProviderGoogle)
	if err != nil {
		log.Printf("failed to get connections: %s", err.Error())
	}

	var btns []telego.InlineKeyboardButton

	for _, conn := range conns {
		email := conn.Metadata["email"].(string)

		btn := tu.InlineKeyboardButton(fmt.Sprintf("%s(%s)", email, conn.ExternalAccountID)).
			WithCallbackData(fmt.Sprintf("gm:%s", conn.ExternalAccountID))
		btns = append(btns, btn)
	}

	authBtn := tu.InlineKeyboardButton("Подключить").
		WithCallbackData("authGm")
	btns = append(btns, authBtn)

	message := tu.Message(
		tu.ID(q.From.ID),
		"Подключенные аккаунты",
	).WithReplyMarkup(tu.InlineKeyboard(
		tu.InlineKeyboardRow(
			btns...,
		),
	))

	_, err = b.bot.SendMessage(ctx, message)
	if err != nil {
		log.Printf("failed to send gm auth message: %s", err.Error())
		return err
	}

	return nil
}

func (b *TgBot) handleGmSubCallback(ctx *th.Context, q telego.CallbackQuery) {
	dataParts := strings.Split(q.Data, ":")
	if len(dataParts) != 2 {
		log.Printf("unexpected callback data: %s", q.Data)
		return
	}

	accountID := dataParts[1]
	err := b.gmSubHandler(ctx.Context(), accountID)
	updText := "Подписка успешно добавлена"
	if err != nil {
		log.Printf("failed to handle gm sub: %s", err.Error())
		updText = "Не удалось подписаться на сообщения"
	}

	switch m := q.Message.(type) {
	case *telego.Message:
		_, err = ctx.Bot().EditMessageText(ctx, &telego.EditMessageTextParams{
			ChatID:    m.Chat.ChatID(),
			MessageID: m.MessageID,
			Text:      updText,
			ParseMode: telego.ModeHTML,
		})
	default:
		log.Printf("failed get message from callback query")
		return
	}
}

//func (b *TgBot) handleGmCallback(ctx *th.Context, q telego.CallbackQuery) error {
//	info, err := b.gmInfoHandler(ctx, q.From.ID)
//	message := tu.Message(
//		tu.ID(q.From.ID),
//		"",
//	)
//
//	if err != nil {
//		message.Text = fmt.Sprintf("failed to get user info: %s", err.Error())
//	} else {
//		message.Text = fmt.Sprintf("User info:\nID: %s\nEmail: %s\nName: %s", info.Id, info.Email, info.Name)
//	}
//
//	_, err = b.bot.SendMessage(ctx, message)
//	if err != nil {
//		log.Printf("failed to send gm auth message: %s", err.Error())
//		return err
//	}
//
//	err = b.handleGmAuth(ctx, q.From.ID)
//	if err != nil {
//		log.Printf("failed to handle gm auth: %s", err.Error())
//	}
//	return nil
//}

func (b *TgBot) updateListMessagesMessage(ctx *th.Context, msg *telego.Message, userID int64, page int) error {
	user, err := b.provider.FindUserByID(ctx, userID)
	if err != nil {
		return fmt.Errorf("failed to find user: %w", err)
	}

	text, err := b.makeListMessagesContent(ctx, userID, user.Username, page)
	if err != nil {
		return fmt.Errorf("failed to make list messages content: %w", err)
	}

	_, err = ctx.Bot().EditMessageText(ctx, &telego.EditMessageTextParams{
		ChatID:    msg.Chat.ChatID(),
		MessageID: msg.MessageID,
		Text:      text,
		ParseMode: telego.ModeHTML,
	})
	if err != nil {
		return fmt.Errorf("failed to update list messages content: %w", err)
	}
	_, err = ctx.Bot().EditMessageReplyMarkup(ctx, (&telego.EditMessageReplyMarkupParams{}).
		WithMessageID(msg.MessageID).
		WithChatID(msg.Chat.ChatID()).
		WithReplyMarkup(b.makeListMessagesKeyboard(ctx, userID, page)))
	if err != nil {
		return fmt.Errorf("failed to update list messages msg: %w", err)
	}
	return nil
}

func (b *TgBot) makeListMessagesContent(ctx *th.Context, userID int64, Username string, page int) (string, error) {
	offset := 0
	if page > 1 {
		offset = 20 * (page - 1)
	}

	msgs, err := b.provider.ListUserMsgs(ctx, userID, 20, int64(offset))
	if err != nil {
		return "", fmt.Errorf("failed to list user msgs: %w", err)
	}

	text, err := templates.ListMessagesTemplate(Username, msgs)
	if err != nil {
		return "", err
	}

	return text, nil
}

func (b *TgBot) makeListMessagesMessage(ctx *th.Context, toID int64, userID int64) (*telego.SendMessageParams, error) {
	keyboard := b.makeListMessagesKeyboard(ctx, userID, 1)

	user, err := b.provider.FindUserByID(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to find user: %w", err)
	}

	text, err := b.makeListMessagesContent(ctx, userID, user.Username, 1)
	return tu.Message(
		tu.ID(toID),
		text,
	).WithReplyMarkup(keyboard).WithParseMode(telego.ModeHTML), nil
}

func (b *TgBot) makeListMessagesKeyboard(ctx context.Context, userID int64, page int) *telego.InlineKeyboardMarkup {
	var btn1, btn2 telego.InlineKeyboardButton

	if page == 1 {
		btn1 = tu.InlineKeyboardButton("назад").
			WithCallbackData("noop")
	} else {
		btn1 = tu.InlineKeyboardButton(fmt.Sprintf("назад(%d)", page-1)).
			WithCallbackData(fmt.Sprintf("page:%s:%d:%d", MsgKeyListMessages, userID, page-1))
	}

	btn2 = tu.InlineKeyboardButton(fmt.Sprintf("далее(%d)", page+1)).
		WithCallbackData(fmt.Sprintf("page:%s:%d:%d", MsgKeyListMessages, userID, page+1))

	keyboard := tu.InlineKeyboard(
		tu.InlineKeyboardRow(
			btn1,
			btn2,
		),
	)

	return keyboard
}

func (b *TgBot) makeChatsMessage(ctx context.Context, id int64) *telego.SendMessageParams {
	btn := tu.KeyboardButton("Выбрать личный чат").
		WithRequestUsers(&telego.KeyboardButtonRequestUsers{
			RequestID:       1,
			UserIsBot:       new(false),
			RequestUsername: new(true),
		})

	keyboard := tu.Keyboard(
		tu.KeyboardRow(
			btn,
		),
	).WithResizeKeyboard()

	message := tu.Message(
		tu.ID(id),
		"Выберите чат",
	).WithReplyMarkup(keyboard)

	return message
}

func (b *TgBot) makeIntegrationsMessage(ctx context.Context, id int64) *telego.SendMessageParams {
	btn := tu.InlineKeyboardButton("Gmail").
		WithCallbackData("gm")

	keyboard := tu.InlineKeyboard(
		tu.InlineKeyboardRow(
			btn,
		),
	)

	message := tu.Message(
		tu.ID(id),
		"Выберите интеграцию",
	).WithReplyMarkup(keyboard)

	return message
}

func (b *TgBot) handleGmAuth(ctx context.Context, userTgID int64) error {
	authURL, err := b.gmAuthHandler(ctx, 0)
	if err != nil {
		log.Printf("failed to get Gmail auth URL: %s", err.Error())
		return nil
	}

	message := tu.Message(
		tu.ID(userTgID),
		"Для авторизации в Gmail, пожалуйста, перейдите по ссылке: "+authURL,
	)

	_, err = b.bot.SendMessage(ctx, message)
	if err != nil {
		log.Printf("failed to send gm auth message: %s", err.Error())
		return err
	}

	return nil
}

func (b *TgBot) SendMessage(ctx context.Context, content string, chatid int64) error {
	chatid = 1393510348
	_, err := b.bot.SendMessage(ctx, tu.MessageWithEntities(
		tu.ID(1393510348),
		tu.Entity(content),
	))
	if err != nil {
		log.Printf("failed to send message: %s", err.Error())
		return err
	}

	return nil
}
