package service

import (
	"attendance-repository/config"
	"context"
	"errors"
	firebase "firebase.google.com/go/v4"
	"firebase.google.com/go/v4/messaging"
	"google.golang.org/api/option"
	"log"
)

type SyncNotification struct {
	Title, Body string
	Data        map[string]string
}
type Notifier interface {
	SendSyncStatus(context.Context, string, SyncNotification) error
}

var ErrUnregisteredToken = errors.New("unregistered FCM token")

type noopNotifier struct{}

func (noopNotifier) SendSyncStatus(context.Context, string, SyncNotification) error { return nil }

type fcmNotifier struct{ client *messaging.Client }

func NewNotifier(cfg config.Config) Notifier {
	var opt option.ClientOption
	if cfg.FirebaseCredentialsJSON != "" {
		opt = option.WithCredentialsJSON([]byte(cfg.FirebaseCredentialsJSON))
	} else if cfg.FirebaseCredentialsFile != "" {
		opt = option.WithCredentialsFile(cfg.FirebaseCredentialsFile)
	} else {
		log.Print("FCM notifications disabled: credentials not configured")
		return noopNotifier{}
	}
	ctx := context.Background()
	app, err := firebase.NewApp(ctx, &firebase.Config{ProjectID: cfg.FirebaseProjectID}, opt)
	if err == nil {
		var client *messaging.Client
		client, err = app.Messaging(ctx)
		if err == nil {
			return fcmNotifier{client}
		}
	}
	log.Print("FCM notifications disabled: initialization failed")
	return noopNotifier{}
}
func (f fcmNotifier) SendSyncStatus(ctx context.Context, token string, n SyncNotification) error {
	if token == "" {
		return nil
	}
	_, err := f.client.Send(ctx, &messaging.Message{Token: token, Notification: &messaging.Notification{Title: n.Title, Body: n.Body}, Data: n.Data, Android: &messaging.AndroidConfig{Priority: "high", Notification: &messaging.AndroidNotification{ChannelID: "sync-status"}}})
	if messaging.IsUnregistered(err) {
		return ErrUnregisteredToken
	}
	return err
}
