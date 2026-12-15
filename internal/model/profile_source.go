package model

import "time"

const (
	AVBase    = "avbase"
	Wikipedia = "jawiki"
)

// ProfileSource is kept separate from film-site identities. A candidate is
// evidence only and must never participate in cast matching or task creation.
type ProfileSource struct {
	AvatarURL  string    `json:"avatar_url,omitempty"`
	Provider   string    `json:"provider"`
	ExternalID int64     `json:"external_id"`
	URL        string    `json:"url"`
	Name       string    `json:"name"`
	Aliases    []string  `json:"aliases"`
	Info       ActorInfo `json:"profile"`
	Biography  string    `json:"biography"`
	Solo       []string  `json:"solo"`
	Common     []string  `json:"common"`
	Reason     string    `json:"reason"`
	Manual     bool      `json:"manual,omitempty"`
	Status     string    `json:"status"`
	Fetched    time.Time `json:"fetched_at"`
}

type ProfileDecision struct {
	Provider   string    `json:"provider"`
	ExternalID int64     `json:"external_id"`
	Action     string    `json:"action"`
	Field      string    `json:"field"`
	Fetched    time.Time `json:"fetched_at"`
}
