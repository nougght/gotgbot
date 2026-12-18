package model

type (
	GmNotificationData struct {
		EmailAddress string `json:"emailAddress"`
		HistoryId    int64  `json:"historyId"`
	}
)
