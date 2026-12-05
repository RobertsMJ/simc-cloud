package natsx

import (
	"fmt"
	"strings"

	"github.com/RobertsMJ/simc-cloud/backend/config"
)

type SubscriberConfig struct {
	StreamName string `env:"STREAM_NAME,required"`
	Subject    string `env:"SUBJECT,required"`
	Buffer     int    `env:"BUFFER" envDefault:"16"`
}

func NewSubscriberConfig(id string) (*SubscriberConfig, error) {
	prefix := strings.ReplaceAll(strings.ToUpper(id), "-", "_")
	cfg, err := config.Parse[SubscriberConfig](fmt.Sprintf("%s_SUBSCRIBER_", prefix))
	if err != nil {
		return nil, fmt.Errorf("parse subscriber config: %w", err)
	}
	if !isValidSubject(cfg.Subject) {
		return nil, fmt.Errorf("invalid subscriber subject: %s", cfg.Subject)
	}

	return cfg, err
}
