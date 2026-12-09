package manager

import (
	"encoding/json"
	"os"
	"strconv"
	"strings"
	"sync"

	"github.com/SplinterHead/halyard/api"
)

const EnvExcludeHalyardUpdates = "HALYARD_EXCLUDE_SELF_UPDATES"

type SettingsManager struct {
	db *DB
	mu sync.RWMutex
}

func NewSettingsManager(db *DB) *SettingsManager {
	return &SettingsManager{
		db: db,
	}
}

func parseEnvBool(raw string) (bool, bool) {
	v := strings.TrimSpace(strings.ToLower(raw))
	switch v {
	case "true", "1", "yes", "on":
		return true, true
	case "false", "0", "no", "off":
		return false, true
	default:
		if parsed, err := strconv.ParseBool(v); err == nil {
			return parsed, true
		}
		return false, false
	}
}

func excludeHalyardEnvOverride() (value bool, set bool) {
	raw, ok := os.LookupEnv(EnvExcludeHalyardUpdates)
	if !ok || strings.TrimSpace(raw) == "" {
		return false, false
	}
	return parseEnvBool(raw)
}

func (m *SettingsManager) GetSettings() api.Settings {
	m.mu.RLock()
	defer m.mu.RUnlock()

	envVal, envSet := excludeHalyardEnvOverride()

	defaultExclude := true
	if envSet {
		defaultExclude = envVal
	}

	defaultSettings := api.Settings{
		GitSyncConcurrency:    5,
		GitSyncInterval:       5,
		ImageUpdateInterval:   0,
		ImageUpdateOnStartup:  false,
		UpdateStacks:          false,
		ExcludeHalyardUpdates: defaultExclude,
	}

	s := defaultSettings
	var val string
	err := m.db.QueryRow("SELECT value FROM settings WHERE key = 'git_sync_concurrency'").Scan(&val)
	if err == nil {
		if unmarshalErr := json.Unmarshal([]byte(val), &s); unmarshalErr != nil {
			s = defaultSettings
		}
	}

	// When HALYARD_EXCLUDE_SELF_UPDATES is explicitly enabled in the environment,
	// enforce exclusion regardless of stored UI state.
	if envSet && envVal {
		s.ExcludeHalyardUpdates = true
		s.ExcludeHalyardUpdatesEnvManaged = true
	} else {
		s.ExcludeHalyardUpdatesEnvManaged = false
	}

	return s
}

func (m *SettingsManager) UpdateSettings(s api.Settings) {
	m.mu.Lock()
	defer m.mu.Unlock()

	// Do not persist the computed env-managed indicator; recompute dynamically on read.
	s.ExcludeHalyardUpdatesEnvManaged = false
	if envVal, envSet := excludeHalyardEnvOverride(); envSet && envVal {
		s.ExcludeHalyardUpdates = true
	}

	data, _ := json.Marshal(s)
	m.db.Exec("INSERT OR REPLACE INTO settings (key, value) VALUES ('git_sync_concurrency', ?)", string(data))
}
