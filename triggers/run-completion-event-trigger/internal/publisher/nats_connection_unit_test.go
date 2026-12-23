//go:build unit

package publisher

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"time"

	"github.com/nats-io/nats.go"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	configLoader "github.com/sky-uk/kfp-operator/triggers/run-completion-event-trigger/cmd/config"
)

var _ = Describe("NATS connection options", func() {
	var (
		dir  string
		auth *configLoader.NATSAuthConfig
	)

	writeFile := func(path, contents string) {
		Expect(os.WriteFile(path, []byte(contents), 0600)).To(Succeed())
	}

	BeforeEach(func() {
		dir = GinkgoT().TempDir()
		auth = &configLoader.NATSAuthConfig{
			ClientAuthFile: filepath.Join(dir, "client-auth"),
			CAFile:         filepath.Join(dir, "ca.crt"),
		}
		writeFile(auth.ClientAuthFile, "username: example-user\npassword: example-password\n")

		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		Expect(err).NotTo(HaveOccurred())
		template := &x509.Certificate{
			SerialNumber: big.NewInt(1), NotBefore: time.Now().Add(-time.Hour),
			NotAfter: time.Now().Add(time.Hour), IsCA: true, BasicConstraintsValid: true,
			KeyUsage: x509.KeyUsageCertSign,
		}
		cert, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
		Expect(err).NotTo(HaveOccurred())
		writeFile(auth.CAFile, string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert})))
	})

	It("keeps the existing unauthenticated connection when auth is not configured", func() {
		options, err := natsOptions(nil)
		Expect(err).NotTo(HaveOccurred())
		Expect(options).To(BeEmpty())
	})

	It("uses the supplied credentials and verifies TLS using the supplied CA", func() {
		options, err := natsOptions(auth)
		Expect(err).NotTo(HaveOccurred())
		var configured nats.Options
		for _, option := range options {
			Expect(option(&configured)).To(Succeed())
		}
		Expect(configured.User).To(Equal("example-user"))
		Expect(configured.Password).To(Equal("example-password"))
		Expect(configured.Secure).To(BeTrue())
		Expect(configured.TLSConfig.RootCAs.Subjects()).To(HaveLen(1))
		Expect(configured.TLSConfig.InsecureSkipVerify).To(BeFalse())
		Expect(configured.TLSConfig.MinVersion).To(Equal(uint16(tls.VersionTLS12)))
	})

	It("rejects incomplete auth configuration and missing files", func() {
		for _, incomplete := range []*configLoader.NATSAuthConfig{
			{}, {ClientAuthFile: auth.ClientAuthFile}, {CAFile: auth.CAFile},
			{ClientAuthFile: filepath.Join(dir, "missing"), CAFile: auth.CAFile},
			{ClientAuthFile: auth.ClientAuthFile, CAFile: filepath.Join(dir, "missing")},
		} {
			_, err := natsOptions(incomplete)
			Expect(err).To(HaveOccurred())
		}
	})

	It("rejects malformed or incomplete credentials without exposing their contents", func() {
		for _, invalid := range []string{
			"username: example-user\n", "password: example-password\n",
			"username: [secret-value", "secret-value",
		} {
			writeFile(auth.ClientAuthFile, invalid)
			_, err := natsOptions(auth)
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).NotTo(ContainSubstring("secret-value"))
		}
	})

	It("rejects an invalid CA", func() {
		writeFile(auth.CAFile, "not a certificate")
		_, err := natsOptions(auth)
		Expect(err).To(MatchError(ContainSubstring("parse NATS CA")))
	})
})
