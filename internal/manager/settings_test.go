package manager

import (
	"path/filepath"
	"testing"

	"github.com/SplinterHead/halyard/api"
)

func TestSettingsDefaultsAndLegacyMigration(t *testing.T) {
	t.Setenv(EnvExcludeHalyardUpdates, "")

	db, err := NewDB(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("failed to create test db: %v", err)
	}
	defer db.Close()

	mgr := NewSettingsManager(db)

	// Fresh DB defaults
	s := mgr.GetSettings()
	if s.ImageUpdateOnStartup {
		t.Fatalf("expected ImageUpdateOnStartup default to be false")
	}
	if !s.ExcludeHalyardUpdates {
		t.Fatalf("expected ExcludeHalyardUpdates default to be true")
	}
	if s.ExcludeHalyardUpdatesEnvManaged {
		t.Fatalf("expected ExcludeHalyardUpdatesEnvManaged to be false when env is unset")
	}

	// Simulate legacy JSON row saved before the new fields existed
	_, err = db.Exec(`INSERT OR REPLACE INTO settings (key, value) VALUES ('git_sync_concurrency', '{"git_sync_interval":10,"git_sync_concurrency":3,"image_update_interval":6,"update_stacks":true}')`)
	if err != nil {
		t.Fatalf("failed to seed legacy settings: %v", err)
	}

	s = mgr.GetSettings()
	if s.ImageUpdateInterval != 6 || !s.UpdateStacks {
		t.Fatalf("expected legacy fields to load, got %+v", s)
	}
	if s.ImageUpdateOnStartup {
		t.Fatalf("expected legacy migration to default ImageUpdateOnStartup=false")
	}
	if !s.ExcludeHalyardUpdates {
		t.Fatalf("expected legacy migration to default ExcludeHalyardUpdates=true")
	}
}

func TestSettingsExcludeHalyardEnvOverride(t *testing.T) {
	db, err := NewDB(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("failed to create test db: %v", err)
	}
	defer db.Close()

	mgr := NewSettingsManager(db)

	// When HALYARD_EXCLUDE_SELF_UPDATES=false, user can toggle freely in UI
	t.Setenv(EnvExcludeHalyardUpdates, "false")
	s := mgr.GetSettings()
	if s.ExcludeHalyardUpdates {
		t.Fatalf("expected initial ExcludeHalyardUpdates=false when env=false and DB empty")
	}
	if s.ExcludeHalyardUpdatesEnvManaged {
		t.Fatalf("expected env_managed=false when env=false")
	}

	// Save explicit UI settings
	mgr.UpdateSettings(api.Settings{
		GitSyncConcurrency:    4,
		GitSyncInterval:       5,
		ImageUpdateInterval:   12,
		ImageUpdateOnStartup:  true,
		UpdateStacks:          true,
		ExcludeHalyardUpdates: false,
	})
	s = mgr.GetSettings()
	if s.ExcludeHalyardUpdates || !s.ImageUpdateOnStartup {
		t.Fatalf("expected saved UI settings to persist when env=false, got %+v", s)
	}

	// When HALYARD_EXCLUDE_SELF_UPDATES=true, exclusion is forced even though DB says false
	t.Setenv(EnvExcludeHalyardUpdates, "true")
	s = mgr.GetSettings()
	if !s.ExcludeHalyardUpdates || !s.ExcludeHalyardUpdatesEnvManaged {
		t.Fatalf("expected env=true to force ExcludeHalyardUpdates=true and env_managed=true, got %+v", s)
	}

	// Attempting to disable via UpdateSettings while env=true keeps it enabled
	mgr.UpdateSettings(api.Settings{
		ImageUpdateInterval:   12,
		ExcludeHalyardUpdates: false,
	})
	s = mgr.GetSettings()
	if !s.ExcludeHalyardUpdates || !s.ExcludeHalyardUpdatesEnvManaged {
		t.Fatalf("expected env=true to remain enforced after UpdateSettings, got %+v", s)
	}
}
