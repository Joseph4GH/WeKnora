package runtime

import (
	"crypto/tls"
	"fmt"
	"strings"

	"github.com/Tencent/WeKnora/internal/config"
)

// ServerTLSConfig builds the TLS configuration for the HTTP server from the
// server.tls config block. It returns (nil, nil) when TLS is disabled so the
// caller can keep serving plain HTTP.
//
// The certificate pair is loaded once at startup; a missing or malformed
// certificate fails fast instead of surfacing on the first client handshake.
func ServerTLSConfig(cfg *config.ServerConfig) (*tls.Config, error) {
	if cfg == nil || cfg.TLS == nil || !cfg.TLS.Enabled {
		return nil, nil
	}
	certFile := strings.TrimSpace(cfg.TLS.CertFile)
	keyFile := strings.TrimSpace(cfg.TLS.KeyFile)
	if certFile == "" || keyFile == "" {
		return nil, fmt.Errorf("server.tls requires both cert_file and key_file")
	}
	minVersion, err := config.TLSMinVersion(cfg.TLS.MinVersion)
	if err != nil {
		return nil, fmt.Errorf("invalid server.tls.min_version: %w", err)
	}
	cert, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		return nil, fmt.Errorf("load server TLS certificate: %w", err)
	}
	return &tls.Config{
		Certificates: []tls.Certificate{cert},
		MinVersion:   minVersion,
	}, nil
}
