package natsx

import "github.com/RobertsMJ/simc-cloud/backend/config"

type ConsumerConfig struct {
	StreamName  string `env:"STREAM_NAME,required"`
	DurableName string `env:"NAME,required"`
	MaxMessages int    `env:"MAX_MESSAGES" envDefault:"1"`
}

func NewConsumerConfig() (*ConsumerConfig, error) {
	return config.Parse[ConsumerConfig]("CONSUMER_")
}
