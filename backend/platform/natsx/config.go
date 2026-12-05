package natsx

import (
	"github.com/RobertsMJ/simc-cloud/backend/config"
)

type NatsConfig struct {
	Url string `env:"QUEUE_URL,required"`
}

func NewNatsConfig() (*NatsConfig, error) {
	return config.Parse[NatsConfig]("")
}
