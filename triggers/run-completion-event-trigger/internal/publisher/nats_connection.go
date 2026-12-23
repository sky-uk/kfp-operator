package publisher

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"os"

	"github.com/nats-io/nats.go"
	configLoader "github.com/sky-uk/kfp-operator/triggers/run-completion-event-trigger/cmd/config"
	"go.yaml.in/yaml/v3"
)

func ConnectNats(config configLoader.NATSConfig) (*nats.Conn, error) {
	options, err := natsOptions(config.Auth)
	if err != nil {
		return nil, err
	}
	conn, err := nats.Connect(config.ServerConfig.ToAddr(), options...)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to NATS: %w", err)
	}
	return conn, nil
}

func natsOptions(auth *configLoader.NATSAuthConfig) ([]nats.Option, error) {
	if auth == nil {
		return nil, nil
	}
	if auth.ClientAuthFile == "" || auth.CAFile == "" {
		return nil, fmt.Errorf("NATS authentication requires a client credentials file and CA file")
	}

	clientAuth, err := os.ReadFile(auth.ClientAuthFile)
	if err != nil {
		return nil, fmt.Errorf("failed to read NATS client credentials: %w", err)
	}
	var credentials struct {
		Username string `yaml:"username"`
		Password string `yaml:"password"`
	}
	decoder := yaml.NewDecoder(bytes.NewReader(clientAuth))
	decoder.KnownFields(true)
	if err := decoder.Decode(&credentials); err != nil {
		return nil, fmt.Errorf("failed to decode NATS client credentials")
	}
	if credentials.Username == "" || credentials.Password == "" {
		return nil, fmt.Errorf("NATS client credentials require username and password")
	}

	caCert, err := os.ReadFile(auth.CAFile)
	if err != nil {
		return nil, fmt.Errorf("failed to read NATS CA certificate: %w", err)
	}
	caPool := x509.NewCertPool()
	if !caPool.AppendCertsFromPEM(caCert) {
		return nil, fmt.Errorf("failed to parse NATS CA certificate")
	}

	return []nats.Option{
		nats.UserInfo(credentials.Username, credentials.Password),
		nats.Secure(&tls.Config{RootCAs: caPool, MinVersion: tls.VersionTLS12}),
	}, nil
}
