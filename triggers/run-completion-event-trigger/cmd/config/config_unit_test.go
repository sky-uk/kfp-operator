//go:build unit

package run_completion_event_trigger

import (
	"os"
	"path/filepath"
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/spf13/viper"
)

func TestRunCompletionEventTriggerConfig(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Run Completion Event Trigger Config Unit Suite")
}

var _ = Context("LoadConfig", func() {

	viper.AddConfigPath(".")

	When("given the default config", func() {
		It("correctly loads config", func() {
			expectedConfig := Config{
				NATSConfig: NATSConfig{
					Subject: "events",
					ServerConfig: ServerConfig{
						Host: "localhost",
						Port: "4222",
					},
				},
				ServerConfig: ServerConfig{
					Host: "localhost",
					Port: "50051",
				},
				MetricsConfig: ServerConfig{
					Host: "localhost",
					Port: "8081",
				},
			}
			config, err := LoadConfig()
			Expect(err).NotTo(HaveOccurred())
			Expect(config).To(Equal(&expectedConfig))
		})
	})

	When("given an environment variable", func() {
		It("correctly overrides config value", func() {
			GinkgoT().Setenv("NATSCONFIG_SERVERCONFIG_PORT", "5000")
			expectedConfig := Config{
				NATSConfig: NATSConfig{
					Subject: "events",
					ServerConfig: ServerConfig{
						Host: "localhost",
						Port: "5000",
					},
				},
				ServerConfig: ServerConfig{
					Host: "localhost",
					Port: "50051",
				},
				MetricsConfig: ServerConfig{
					Host: "localhost",
					Port: "8081",
				},
			}
			config, err := LoadConfig()
			Expect(err).NotTo(HaveOccurred())
			Expect(config).To(Equal(&expectedConfig))
		})

	})

	When("given JetStream client file paths", func() {
		It("loads the auth configuration", func() {
			dir := GinkgoT().TempDir()
			path := filepath.Join(dir, "config.yaml")
			contents := "natsConfig:\n  serverConfig:\n    host: eventbus-test-events-js-svc.test.svc\n    port: 4222\n" +
				"  auth:\n    clientAuthFile: /etc/nats/client/client-auth\n    caFile: /etc/nats/ca/ca.crt\n"
			Expect(os.WriteFile(path, []byte(contents), 0600)).To(Succeed())
			viper.Reset()
			viper.AddConfigPath(dir)
			defer viper.Reset()

			config, err := LoadConfig()
			Expect(err).NotTo(HaveOccurred())
			Expect(config.NATSConfig.Auth).To(Equal(&NATSAuthConfig{
				ClientAuthFile: "/etc/nats/client/client-auth",
				CAFile:         "/etc/nats/ca/ca.crt",
			}))
		})
	})
})
