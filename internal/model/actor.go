package model

import (
	"encoding/json"
	"strings"
	"time"
)

// ActorRef is an observation from a detail page, not a local identity.
type ActorRef struct {
	Name       string `json:"name"`
	ExternalID string `json:"external_id"`
	URL        string `json:"url"`
}

type ActorSummary struct {
	AvatarVersion int64  `json:"avatar_version"`
	Favorite      bool   `json:"favorite"`
	ID            int64  `json:"id"`
	Name          string `json:"name"`
}

type ActorSource struct {
	ActorRef
	Source         string     `json:"source"`
	ProfileAliases []string   `json:"profile_aliases"`
	Synced         *time.Time `json:"synced_at"`
}

type ActorProfile struct {
	ActorRef
	Aliases []string
	Avatar  []byte
}

type Actor struct {
	AvatarLocked bool        `json:"avatar_locked"`
	Chinese      *ChineseBio `json:"chinese,omitempty"`
	Info         *ActorInfo  `json:"profile,omitempty"`
	NameLocked   bool        `json:"name_locked"`
	Unread       int         `json:"unread"`
	LastUnreadID int64       `json:"last_unread_id"`
	Biography    string      `json:"biography"`
	ActorSummary
	Aliases []string      `json:"aliases"`
	Remark  string        `json:"remark"`
	Created time.Time     `json:"created_at"`
	Sources []ActorSource `json:"sources"`
	Count   int           `json:"item_count"`
	Latest  *time.Time    `json:"latest_item_at"`
}

type ActorCategory struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Count int    `json:"item_count"`
}

type RecentItem struct {
	CoverVersion int64      `json:"cover_version"`
	BookmarkedAt *time.Time `json:"bookmarked_at"`
	ID           int64      `json:"id"`
	Number       string     `json:"number"`
	Title        string     `json:"title"`
	Created      time.Time  `json:"created"`
}

type ActorDetail struct {
	Maintenance        MaintenanceStatus `json:"maintenance"`
	TranslationEnabled bool              `json:"translation_enabled"`
	ProfileOrigins     map[string]string `json:"profile_origins"`
	ProfileSources     []ProfileSource   `json:"profile_sources"`
	Bookmarked         int               `json:"bookmarked_count"`
	Series             []ActorSeries     `json:"series"`
	History            json.RawMessage   `json:"name_history"`
	Actor
	Categories []ActorCategory `json:"categories"`
	Recent     []RecentItem    `json:"recent"`
}

type ActorSeries struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Count int    `json:"item_count"`
}

func (it Item) ActorNames() string {
	names := make([]string, 0, len(it.Actors))
	for _, a := range it.Actors {
		names = append(names, a.Name)
	}
	return strings.Join(names, ", ")
}
