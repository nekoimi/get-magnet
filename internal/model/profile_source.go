package model

import "time"

// ProfileSource is kept separate from film-site identities. A candidate is
// evidence only and must never participate in cast matching or task creation.
type ProfileSource struct {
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
