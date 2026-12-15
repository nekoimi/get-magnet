package model

import "time"

type SeriesRef struct {
	Source     string `json:"source"`
	ExternalID string `json:"external_id"`
	Name       string `json:"name"`
	URL        string `json:"url"`
	Studio     string `json:"studio,omitempty"`
}

type SeriesSummary struct {
	FavoritedAt *time.Time `json:"favorited_at"`
	ID          int64      `json:"id"`
	Name        string     `json:"name"`
}

type Series struct {
	SeriesSummary
	Unread       int         `json:"unread"`
	LastUnreadID int64       `json:"last_unread_id"`
	Studio       string      `json:"studio"`
	Aliases      []string    `json:"aliases"`
	Sources      []SeriesRef `json:"sources"`
	Count        int         `json:"item_count"`
	Bookmarked   int         `json:"bookmarked_count"`
}
