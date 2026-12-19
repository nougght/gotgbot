package model

import "time"

type (
	GmNotificationData struct {
		EmailAddress string `json:"emailAddress"`
		HistoryId    uint64 `json:"historyId"`
	}
	EmailPayload struct {
		From    []string
		To      []string
		Cc      []string
		Subject string
		Text    string
		HTML    string
		Date    time.Time
		//Attachments []Attachment
	}
)
