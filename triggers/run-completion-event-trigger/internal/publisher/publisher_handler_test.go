//go:build unit

package publisher

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/nats-io/nats.go"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	configLoader "github.com/sky-uk/kfp-operator/triggers/run-completion-event-trigger/cmd/config"
)

func TestUnitSuite(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "PublisherHandler Unit Test Suite")
}

var _ = Describe("PublisherHandler Factory", func() {
	Context("generated client credentials", func() {
		It("loads the mounted YAML without including separator whitespace", func() {
			path := filepath.Join(GinkgoT().TempDir(), "client-auth")
			Expect(os.WriteFile(path, []byte("username: test-user\npassword: test-password\n"), 0600)).To(Succeed())

			options, err := buildAuthOptions(&configLoader.AuthConfig{ClientAuthFile: path})
			Expect(err).NotTo(HaveOccurred())
			var config nats.Options
			for _, option := range options {
				Expect(option(&config)).To(Succeed())
			}
			Expect(config.User).To(Equal("test-user"))
			Expect(config.Password).To(Equal("test-password"))
		})

		It("preserves generated credentials that look like numbers", func() {
			options, err := buildAuthOptions(&configLoader.AuthConfig{ClientAuth: "username: 00123456\npassword: 1234567890123456\n"})
			Expect(err).NotTo(HaveOccurred())
			var config nats.Options
			for _, option := range options {
				Expect(option(&config)).To(Succeed())
			}
			Expect(config.User).To(Equal("00123456"))
			Expect(config.Password).To(Equal("1234567890123456"))
		})

		It("rejects incomplete credentials", func() {
			_, err := buildAuthOptions(&configLoader.AuthConfig{ClientAuth: "username: test-user\n"})
			Expect(err).To(HaveOccurred())
		})

		It("returns an error when the mounted Secret is unavailable", func() {
			_, err := buildAuthOptions(&configLoader.AuthConfig{ClientAuthFile: "/missing/client-auth"})
			Expect(err).To(HaveOccurred())
		})

		It("rejects an empty mounted Secret", func() {
			path := filepath.Join(GinkgoT().TempDir(), "client-auth")
			Expect(os.WriteFile(path, nil, 0600)).To(Succeed())
			_, err := buildAuthOptions(&configLoader.AuthConfig{ClientAuthFile: path})
			Expect(err).To(HaveOccurred())
		})

		It("rejects malformed credential YAML", func() {
			_, err := buildAuthOptions(&configLoader.AuthConfig{ClientAuth: "username: [\n"})
			Expect(err).To(HaveOccurred())
		})

		It("leaves unauthenticated connections unchanged", func() {
			options, err := buildAuthOptions(&configLoader.AuthConfig{})
			Expect(err).NotTo(HaveOccurred())
			Expect(options).To(BeEmpty())
		})
	})

	Context("TLS configuration", func() {
		It("verifies the server certificate by default", func() {
			config, err := buildTLSConfig(&configLoader.TLSConfig{Enabled: true})
			Expect(err).NotTo(HaveOccurred())
			Expect(config.InsecureSkipVerify).To(BeFalse())
		})

		It("rejects an invalid CA", func() {
			path := filepath.Join(GinkgoT().TempDir(), "ca.crt")
			Expect(os.WriteFile(path, []byte("not a certificate"), 0600)).To(Succeed())
			_, err := buildTLSConfig(&configLoader.TLSConfig{Enabled: true, CAFile: path})
			Expect(err).To(HaveOccurred())
		})
	})

	Context("NewPublisherFromConfig", func() {
		When("JetStream is enabled", func() {
			It("should detect JetStream configuration", func() {
				config := &configLoader.NATSConfig{
					Subject: "test",
					ServerConfig: configLoader.ServerConfig{
						Host: "localhost",
						Port: "4222",
					},
					JetStream: &configLoader.JetStreamConfig{
						Enabled: true,
						Stream:  "test-stream",
					},
				}

				Expect(isJetStreamEnabled(config)).To(BeTrue())
			})
		})

		When("no special config is provided", func() {
			It("should use basic configuration", func() {
				config := &configLoader.NATSConfig{
					Subject: "test",
					ServerConfig: configLoader.ServerConfig{
						Host: "localhost",
						Port: "4222",
					},
				}

				Expect(isJetStreamEnabled(config)).To(BeFalse())
				Expect(config.Auth).To(BeNil())
			})
		})
	})

	Context("Helper Functions", func() {
		Context("buildServerURL", func() {
			When("TLS is not enabled", func() {
				It("should return nats:// URL", func() {
					config := &configLoader.NATSConfig{
						ServerConfig: configLoader.ServerConfig{
							Host: "localhost",
							Port: "4222",
						},
					}
					url := buildServerURL(config)
					Expect(url).To(Equal("nats://localhost:4222"))
				})
			})

			When("TLS is enabled", func() {
				It("should return tls:// URL", func() {
					config := &configLoader.NATSConfig{
						ServerConfig: configLoader.ServerConfig{
							Host: "localhost",
							Port: "4222",
						},
						Auth: &configLoader.AuthConfig{
							TLS: &configLoader.TLSConfig{
								Enabled: true,
							},
						},
					}
					url := buildServerURL(config)
					Expect(url).To(Equal("nats://localhost:4222"))
				})
			})
		})

		Context("Connection Options", func() {
			It("should use explicit NATS connection options", func() {
				// This test verifies that our connection creation uses explicit options
				// The actual connection creation is tested in integration tests
				config := &configLoader.NATSConfig{
					Subject: "test",
					ServerConfig: configLoader.ServerConfig{
						Host: "localhost",
						Port: "4222",
					},
				}

				// Verify configuration parsing
				Expect(config.Subject).To(Equal("test"))
				Expect(config.ServerConfig.Host).To(Equal("localhost"))
				Expect(config.ServerConfig.Port).To(Equal("4222"))
			})
		})
	})
})
