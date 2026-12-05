package natsx

import (
	"fmt"
	"strings"

	"github.com/RobertsMJ/simc-cloud/backend/config"
)

type NatsConfig struct {
	Url string `env:"QUEUE_URL,required"`
}

func NewNatsConfig() (*NatsConfig, error) {
	return config.Parse[NatsConfig]("")
}

type ConsumerConfig struct {
	StreamName  string `env:"STREAM_NAME,required"`
	DurableName string `env:"NAME,required"`
	MaxMessages int    `env:"MAX_MESSAGES" envDefault:"1"`
}

func NewConsumerConfig() (*ConsumerConfig, error) {
	return config.Parse[ConsumerConfig]("CONSUMER_")
}

type PublisherConfig struct {
	StreamName string `env:"STREAM_NAME,required"`
	Subject    string `env:"SUBJECT,required"`
}

func NewPublisherConfig(id string) (*PublisherConfig, error) {
	prefix := strings.ReplaceAll(strings.ToUpper(id), "-", "_")
	cfg, err := config.Parse[PublisherConfig](fmt.Sprintf("%s_PUBLISHER_", prefix))

	if !isValidSubject(cfg.Subject) {
		return nil, fmt.Errorf("invalid subject: %s", cfg.Subject)
	}

	return cfg, err
}

// nats subject wildcard characters
const wildcardChars = ".*>"

func endsWithWildcard(subject string) bool {
	if len(subject) == 0 {
		return false
	}
	return strings.IndexByte(wildcardChars, subject[len(subject)-1]) != -1
}

func isValidSubject(subject string) bool {
	return !endsWithWildcard(subject)
}

func isValidSubjectSuffix(suffix string) bool {
	return !strings.ContainsAny(suffix, wildcardChars)
}
