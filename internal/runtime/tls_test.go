package runtime

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Tencent/WeKnora/internal/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func writeSelfSignedCert(t *testing.T) (certFile, keyFile string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "localhost"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:     []string{"localhost"},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	require.NoError(t, err)
	keyDER, err := x509.MarshalECPrivateKey(key)
	require.NoError(t, err)

	dir := t.TempDir()
	certFile = filepath.Join(dir, "server.crt")
	keyFile = filepath.Join(dir, "server.key")
	require.NoError(t, os.WriteFile(certFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600))
	require.NoError(t, os.WriteFile(keyFile, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}), 0o600))
	return certFile, keyFile
}

func TestServerTLSConfigDisabled(t *testing.T) {
	cfg, err := ServerTLSConfig(nil)
	require.NoError(t, err)
	assert.Nil(t, cfg)

	cfg, err = ServerTLSConfig(&config.ServerConfig{TLS: &config.ServerTLSConfig{Enabled: false}})
	require.NoError(t, err)
	assert.Nil(t, cfg)
}

func TestServerTLSConfigValidation(t *testing.T) {
	_, err := ServerTLSConfig(&config.ServerConfig{TLS: &config.ServerTLSConfig{Enabled: true}})
	require.Error(t, err)

	_, err = ServerTLSConfig(&config.ServerConfig{TLS: &config.ServerTLSConfig{
		Enabled: true, CertFile: "/nonexistent/server.crt", KeyFile: "/nonexistent/server.key",
	}})
	require.Error(t, err)
}

func TestServerTLSConfigLoadsCertificate(t *testing.T) {
	certFile, keyFile := writeSelfSignedCert(t)
	for _, tc := range []struct {
		minVersion string
		want       uint16
	}{
		{minVersion: "", want: tls.VersionTLS12},
		{minVersion: "1.3", want: tls.VersionTLS13},
	} {
		t.Run(tc.minVersion, func(t *testing.T) {
			cfg, err := ServerTLSConfig(&config.ServerConfig{TLS: &config.ServerTLSConfig{
				Enabled: true, CertFile: certFile, KeyFile: keyFile, MinVersion: tc.minVersion,
			}})
			require.NoError(t, err)
			require.NotNil(t, cfg)
			assert.Equal(t, tc.want, cfg.MinVersion)
			require.Len(t, cfg.Certificates, 1)
		})
	}

	_, err := ServerTLSConfig(&config.ServerConfig{TLS: &config.ServerTLSConfig{
		Enabled: true, CertFile: certFile, KeyFile: keyFile, MinVersion: "1.1",
	}})
	require.Error(t, err)
}
