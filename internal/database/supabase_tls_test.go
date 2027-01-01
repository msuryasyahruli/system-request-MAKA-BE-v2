package database

import (
	"testing"

	"github.com/lib/pq"
)

func TestConfigurePoolerTLS(t *testing.T) {
	const host = "aws-0-region.pooler.supabase.com"
	for _, tc := range []struct {
		name, host, root string
		mode             pq.SSLMode
		bundled          bool
	}{
		{"serverless default", host, "", pq.SSLModeVerifyFull, true},
		{"legacy CA path", host, "supabase-prod-ca.crt", pq.SSLModeVerifyFull, true},
		{"custom CA", host, "custom.crt", pq.SSLModeVerifyFull, false},
		{"system CA", host, "system", pq.SSLModeVerifyFull, false},
		{"local PostgreSQL", "127.0.0.1", "", pq.SSLModeVerifyFull, false},
		{"explicit TLS mode", host, "", pq.SSLModeVerifyCA, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := pq.Config{Host: tc.host, SSLMode: tc.mode, SSLRootCert: tc.root}
			if err := configurePoolerTLS(&cfg); err != nil {
				t.Fatal(err)
			}
			wantMode, wantRoot := tc.mode, tc.root
			if tc.bundled {
				wantMode = pq.SSLMode("pqgo-maka-supabase-" + tc.host)
				wantRoot = ""
			}
			if cfg.SSLMode != wantMode || cfg.SSLRootCert != wantRoot {
				t.Fatal("unexpected TLS mode or certificate source")
			}
		})
	}
}
