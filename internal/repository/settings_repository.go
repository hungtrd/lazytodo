package repository

// Settings holds preferences that live beside the task store so they travel
// with the sync repository.
type Settings struct {
	Vertical  *bool `json:"vertical,omitempty"`
	UpdatedAt int64 `json:"updated_at,omitempty"`
}

type SettingsRepository interface {
	Load() (Settings, error)
	Save(Settings) error
}
