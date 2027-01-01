package model

import "time"

type Maintenance struct {
	Enabled        bool   `json:"enabled"`
	OnDiscovery    bool   `json:"on_discovery"`
	FavoritesOnly  bool   `json:"favorites_only"`
	AVBase         bool   `json:"avbase"`
	AutoBindName   bool   `json:"auto_bind_name"`
	Wiki           bool   `json:"jawiki"`
	Translate      bool   `json:"translate"`
	Cron           string `json:"cron"`
	FavoriteDays   int    `json:"favorite_days"`
	RegularDays    int    `json:"regular_days"`
	IncompleteDays int    `json:"incomplete_days"`
	MissingDays    int    `json:"missing_days"`
	RetryDays      int    `json:"retry_days"`
	Limit          int    `json:"limit"`
}

type Attempt struct {
	Due      bool       `json:"-"`
	Provider string     `json:"provider"`
	Outcome  string     `json:"outcome"`
	Error    string     `json:"error"`
	Last     *time.Time `json:"last"`
	Next     *time.Time `json:"next"`
}

type MaintenanceStatus struct {
	Enabled  bool      `json:"enabled"`
	Paused   bool      `json:"paused"`
	Eligible bool      `json:"eligible"`
	Attempts []Attempt `json:"attempts"`
}

type ChineseBio struct {
	Text    string     `json:"text"`
	Locked  bool       `json:"locked"`
	Model   string     `json:"model"`
	Updated *time.Time `json:"updated_at"`
	Stale   bool       `json:"stale"`
}
