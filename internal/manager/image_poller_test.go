package manager

import (
	"testing"
	"time"

	"github.com/SplinterHead/halyard/api"
)

func TestImageMatches(t *testing.T) {
	tests := []struct {
		serviceImage string
		targetRepo   string
		targetTag    string
		expected     bool
	}{
		{"nginx:latest", "nginx", "latest", true},
		{"docker.io/library/nginx:latest", "nginx", "latest", true},
		{"library/nginx:latest", "nginx", "latest", true},
		{"nginx:latest@sha256:1234567890abcdef", "nginx", "latest", true},
		{"nginx", "nginx", "latest", true},
		{"redis:7", "redis", "7", true},
		{"redis:7", "redis", "latest", false},
		{"ghcr.io/splinterhead/halyard-agent:1.1.0", "ghcr.io/splinterhead/halyard-agent", "1.1.0", true},
		{"myorg/app:v1@sha256:deadbeef", "myorg/app", "v1", true},
		{"otherorg/app:v1", "myorg/app", "v1", false},
	}

	for _, tc := range tests {
		actual := imageMatches(tc.serviceImage, tc.targetRepo, tc.targetTag)
		if actual != tc.expected {
			t.Errorf("imageMatches(%q, %q, %q) = %v; want %v",
				tc.serviceImage, tc.targetRepo, tc.targetTag, actual, tc.expected)
		}
	}
}

func TestNormalizeImageRef(t *testing.T) {
	tests := []struct {
		input       string
		expectedRepo string
		expectedTag  string
	}{
		{"nginx", "nginx", "latest"},
		{"nginx:1.25", "nginx", "1.25"},
		{"docker.io/library/ubuntu:22.04", "ubuntu", "22.04"},
		{"ghcr.io/foo/bar:latest@sha256:abc", "ghcr.io/foo/bar", "latest"},
		{"linuxserver/sonarr:latest@sha256:44b06045a98bc1f237b9ffefc4b28dab64cb29305e4a2a94875ae93b5224e4cc", "linuxserver/sonarr", "latest"},
		{"localhost:5000/app:1.0", "localhost:5000/app", "1.0"},
		{"registry.example.com:5000/org/app:v2.1@sha256:deadbeef", "registry.example.com:5000/org/app", "v2.1"},
		{"localhost:5000/app", "localhost:5000/app", "latest"},
	}

	for _, tc := range tests {
		repo, tag := normalizeImageRef(tc.input)
		if repo != tc.expectedRepo || tag != tc.expectedTag {
			t.Errorf("normalizeImageRef(%q) = (%q, %q); want (%q, %q)",
				tc.input, repo, tag, tc.expectedRepo, tc.expectedTag)
		}
	}
}


func TestShouldTriggerScheduledPoll(t *testing.T) {
	now := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)

	tests := []struct {
		name     string
		lastRun  time.Time
		settings api.Settings
		want     bool
	}{
		{
			name:     "disabled interval never runs",
			lastRun:  time.Time{},
			settings: api.Settings{ImageUpdateInterval: 0, ImageUpdateOnStartup: true},
			want:     false,
		},
		{
			name:     "startup disabled blocks immediate run when lastRun is zero",
			lastRun:  time.Time{},
			settings: api.Settings{ImageUpdateInterval: 6, ImageUpdateOnStartup: false},
			want:     false,
		},
		{
			name:     "startup enabled allows immediate run when lastRun is zero",
			lastRun:  time.Time{},
			settings: api.Settings{ImageUpdateInterval: 6, ImageUpdateOnStartup: true},
			want:     true,
		},
		{
			name:     "before interval elapsed does not run",
			lastRun:  now.Add(-5 * time.Hour),
			settings: api.Settings{ImageUpdateInterval: 6, ImageUpdateOnStartup: false},
			want:     false,
		},
		{
			name:     "after interval elapsed runs",
			lastRun:  now.Add(-6 * time.Hour),
			settings: api.Settings{ImageUpdateInterval: 6, ImageUpdateOnStartup: false},
			want:     true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := shouldTriggerScheduledPoll(tc.lastRun, now, tc.settings)
			if got != tc.want {
				t.Errorf("shouldTriggerScheduledPoll() = %v; want %v", got, tc.want)
			}
		})
	}
}

func TestDiscoverInUseImagesExcludesUnusedStoppedAndHalyard(t *testing.T) {
	oldTime := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	newTime := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

	nodeHostnames := map[string]string{"n1": "manager-1", "n2": "worker-1"}
	nodeArch := map[string]string{"n1": "x86_64", "n2": "x86_64"}
	activeNodes := []string{"n1", "n2"}

	allImages := []api.ImageInfo{
		// Running active service image
		{ID: "sha256:nginx-running", Repository: "nginx", Tag: "latest", NodeID: "n1", Node: "manager-1", Architecture: "x86_64", InUse: true, Running: true, CreatedAt: newTime},
		// Older unused duplicate of nginx:latest on same node — must NOT overwrite NodeMap ID
		{ID: "sha256:nginx-stale-unused", Repository: "nginx", Tag: "latest", NodeID: "n1", Node: "manager-1", Architecture: "x86_64", InUse: false, Running: false, CreatedAt: newTime.Add(time.Hour)},
		// Unused image from a merged branch sitting on disk — must be completely ignored
		{ID: "sha256:merged-branch", Repository: "ghcr.io/splinterhead/halyard-manager", Tag: "feature-merged", NodeID: "n1", Node: "manager-1", Architecture: "x86_64", InUse: false, Running: false, CreatedAt: oldTime},
		// Exited container image — InUse=true but Running=false — must be ignored
		{ID: "sha256:exited-app", Repository: "myorg/old-app", Tag: "v1", NodeID: "n2", Node: "worker-1", Architecture: "x86_64", InUse: true, Running: false, CreatedAt: oldTime},
		// Active standalone running container — must be included
		{ID: "sha256:redis-running", Repository: "redis", Tag: "7", NodeID: "n2", Node: "worker-1", Architecture: "x86_64", InUse: true, Running: true, CreatedAt: newTime},
		// Running Halyard manager & agent images
		{ID: "sha256:halyard-mgr", Repository: "ghcr.io/splinterhead/halyard-manager", Tag: "latest", NodeID: "n1", Node: "manager-1", Architecture: "x86_64", InUse: true, Running: true, CreatedAt: newTime},
		{ID: "sha256:halyard-agt", Repository: "ghcr.io/splinterhead/halyard-agent", Tag: "latest", NodeID: "n2", Node: "worker-1", Architecture: "x86_64", InUse: true, Running: true, CreatedAt: newTime},
		// Running custom-named service inside Halyard's own stack
		{ID: "sha256:custom-self", Repository: "myregistry/controlplane", Tag: "v2", NodeID: "n1", Node: "manager-1", Architecture: "x86_64", InUse: true, Running: true, CreatedAt: newTime},
		// Stopped service image on disk
		{ID: "sha256:stopped-svc", Repository: "myorg/stopped", Tag: "latest", NodeID: "n2", Node: "worker-1", Architecture: "x86_64", InUse: false, Running: false, CreatedAt: oldTime},
	}

	services := []api.Service{
		{ID: "svc-nginx", Name: "web_nginx", Stack: "web", Image: "nginx:latest", Mode: "replicated", Replicas: 1, Running: 1},
		{ID: "svc-stopped", Name: "web_stopped", Stack: "web", Image: "myorg/stopped:latest", Mode: "replicated", Replicas: 0, Running: 0},
		{ID: "svc-mgr", Name: "halyard_manager", Stack: "halyard", Image: "ghcr.io/splinterhead/halyard-manager:latest", Mode: "replicated", Replicas: 1, Running: 1},
		{ID: "svc-agt", Name: "halyard_agent", Stack: "halyard", Image: "ghcr.io/splinterhead/halyard-agent:latest", Mode: "global", Replicas: 2, Running: 2},
		{ID: "svc-custom-stack", Name: "ops_cp", Stack: "ops", Image: "myregistry/controlplane:v2", Mode: "replicated", Replicas: 1, Running: 1},
	}

	serviceNodesMap := map[string]map[string]bool{
		"svc-nginx":        {"n1": true},
		"svc-mgr":          {"n1": true},
		"svc-custom-stack": {"n1": true},
	}

	self := selfIdentity{Stack: "ops", ServiceID: "svc-custom-stack"}

	// Case 1: excludeHalyard = true
	got := discoverInUseImages(allImages, services, serviceNodesMap, nodeHostnames, nodeArch, activeNodes, true, self)

	if len(got) != 2 {
		t.Fatalf("expected exactly 2 in-use non-Halyard images (nginx:latest, redis:7), got %d: %+v", len(got), got)
	}
	nginxEntry, ok := got["nginx:latest|x86_64"]
	if !ok {
		t.Fatalf("expected nginx:latest|x86_64 to be discovered")
	}
	if nginxEntry.NodeMap["n1"] != "sha256:nginx-running" {
		t.Fatalf("expected nginx localImageID to be running image 'sha256:nginx-running', got %q", nginxEntry.NodeMap["n1"])
	}
	if _, ok := got["redis:7|x86_64"]; !ok {
		t.Fatalf("expected running standalone redis:7|x86_64 to be discovered")
	}
	for _, forbidden := range []string{
		"ghcr.io/splinterhead/halyard-manager:feature-merged|x86_64",
		"ghcr.io/splinterhead/halyard-manager:latest|x86_64",
		"ghcr.io/splinterhead/halyard-agent:latest|x86_64",
		"myregistry/controlplane:v2|x86_64",
		"myorg/old-app:v1|x86_64",
		"myorg/stopped:latest|x86_64",
	} {
		if _, exists := got[forbidden]; exists {
			t.Errorf("did not expect %q to be included when excludeHalyard=true", forbidden)
		}
	}

	// Case 2: excludeHalyard = false -> Halyard's active services ARE included, while unused/merged-branch/stopped remain excluded
	gotWithHalyard := discoverInUseImages(allImages, services, serviceNodesMap, nodeHostnames, nodeArch, activeNodes, false, self)
	if _, ok := gotWithHalyard["ghcr.io/splinterhead/halyard-manager:latest|x86_64"]; !ok {
		t.Errorf("expected active halyard-manager:latest to be included when excludeHalyard=false")
	}
	if _, ok := gotWithHalyard["ghcr.io/splinterhead/halyard-agent:latest|x86_64"]; !ok {
		t.Errorf("expected active halyard-agent:latest to be included when excludeHalyard=false")
	}
	if _, ok := gotWithHalyard["ghcr.io/splinterhead/halyard-manager:feature-merged|x86_64"]; ok {
		t.Errorf("unused merged-branch image must NEVER be included even when excludeHalyard=false")
	}
	if _, ok := gotWithHalyard["myorg/old-app:v1|x86_64"]; ok {
		t.Errorf("exited container image must NEVER be included")
	}
}
