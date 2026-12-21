package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTLSMinVersion(t *testing.T) {
	for _, tc := range []struct {
		input   string
		want    uint16
		wantErr bool
	}{
		{input: "", want: 0x0303}, // tls.VersionTLS12
		{input: "1.2", want: 0x0303},
		{input: "TLS1.2", want: 0x0303},
		{input: "1.3", want: 0x0304}, // tls.VersionTLS13
		{input: "tls13", want: 0x0304},
		{input: "1.1", wantErr: true},
		{input: "bogus", wantErr: true},
	} {
		t.Run(tc.input, func(t *testing.T) {
			got, err := TLSMinVersion(tc.input)
			if tc.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestValidateConfigServerTLS(t *testing.T) {
	valid := &ServerConfig{
		Port: 8080,
		TLS: &ServerTLSConfig{
			Enabled:  true,
			CertFile: "/etc/weknora/tls/server.crt",
			KeyFile:  "/etc/weknora/tls/server.key",
		},
	}
	require.NoError(t, ValidateConfig(&Config{Server: valid}))

	for _, tc := range []struct {
		name string
		tls  *ServerTLSConfig
		want string
	}{
		{
			name: "enabled without cert",
			tls:  &ServerTLSConfig{Enabled: true, KeyFile: "server.key"},
			want: "server.tls.cert_file is required",
		},
		{
			name: "enabled without key",
			tls:  &ServerTLSConfig{Enabled: true, CertFile: "server.crt"},
			want: "server.tls.key_file is required",
		},
		{
			name: "invalid min version",
			tls:  &ServerTLSConfig{Enabled: false, MinVersion: "1.0"},
			want: "server.tls.min_version",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateConfig(&Config{Server: &ServerConfig{Port: 8080, TLS: tc.tls}})
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.want)
		})
	}

	// Disabled TLS does not require certificate paths.
	require.NoError(t, ValidateConfig(&Config{Server: &ServerConfig{Port: 8080, TLS: &ServerTLSConfig{}}}))
}

func TestApplyServerEnvOverrides(t *testing.T) {
	t.Setenv("SERVER_TLS_ENABLED", "true")
	t.Setenv("SERVER_TLS_CERT_FILE", "/run/secrets/tls.crt")
	t.Setenv("SERVER_TLS_KEY_FILE", "/run/secrets/tls.key")
	t.Setenv("SERVER_TLS_MIN_VERSION", "1.3")

	cfg := &Config{}
	applyServerEnvOverrides(cfg)
	require.NotNil(t, cfg.Server)
	require.NotNil(t, cfg.Server.TLS)
	assert.True(t, cfg.Server.TLS.Enabled)
	assert.Equal(t, "/run/secrets/tls.crt", cfg.Server.TLS.CertFile)
	assert.Equal(t, "/run/secrets/tls.key", cfg.Server.TLS.KeyFile)
	assert.Equal(t, "1.3", cfg.Server.TLS.MinVersion)

	t.Setenv("SERVER_TLS_ENABLED", "false")
	applyServerEnvOverrides(cfg)
	assert.False(t, cfg.Server.TLS.Enabled)
}
