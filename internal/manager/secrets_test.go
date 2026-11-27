package manager

import (
	"testing"

	"github.com/docker/docker/api/types/swarm"
)

func TestExtractSecretRefs(t *testing.T) {
	refs := []*swarm.SecretReference{
		nil,
		{
			SecretID:   "sec1",
			SecretName: "db_password",
		},
		{
			SecretID:   "sec2",
			SecretName: "cf_token",
			File: &swarm.SecretReferenceFileTarget{
				Name: "cloudflare_api_key",
			},
		},
		{
			SecretID:   "sec3",
			SecretName: "tls_key",
			File: &swarm.SecretReferenceFileTarget{
				Name: "/etc/certs/tls.key",
			},
		},
	}

	got := extractSecretRefs(refs)
	if len(got) != 3 {
		t.Fatalf("expected 3 secret refs, got %d", len(got))
	}

	cases := []struct {
		id     string
		name   string
		target string
	}{
		{"sec1", "db_password", "/run/secrets/db_password"},
		{"sec2", "cf_token", "/run/secrets/cloudflare_api_key"},
		{"sec3", "tls_key", "/etc/certs/tls.key"},
	}

	for i, tc := range cases {
		if got[i].ID != tc.id || got[i].Name != tc.name || got[i].Target != tc.target {
			t.Errorf("case %d: got %+v, want %+v", i, got[i], tc)
		}
	}

	if empty := extractSecretRefs(nil); empty == nil || len(empty) != 0 {
		t.Fatalf("expected non-nil empty slice for nil input, got %#v", empty)
	}
}
