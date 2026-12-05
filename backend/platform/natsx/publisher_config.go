package natsx

import (
	"fmt"
	"strings"

	"github.com/RobertsMJ/simc-cloud/backend/config"
)

type PublisherConfig struct {
	StreamName string `env:"STREAM_NAME,required"`
	Subject    string `env:"SUBJECT,required"`
}

func NewPublisherConfig(id string) (*PublisherConfig, error) {
	prefix := strings.ReplaceAll(strings.ToUpper(id), "-", "_")
	cfg, err := config.Parse[PublisherConfig](fmt.Sprintf("%s_PUBLISHER_", prefix))
	if err != nil {
		return nil, fmt.Errorf("parse publisher config: %w", err)
	}
	if !isValidSubject(cfg.Subject) {
		return nil, fmt.Errorf("invalid publisher subject: %s", cfg.Subject)
	}

	return cfg, err
}
