package model

import "time"

type Run struct {
	Translated      int        `json:"translated"`
	PendingProfiles int        `json:"pending_profiles"`
	AddedSubtitles  int        `json:"added_subtitles"`
	AddedCensored   int        `json:"added_censored"`
	AddedLTX        int        `json:"added_ltx"`
	Upgraded        int        `json:"upgraded"`
	Skipped         int        `json:"skipped"`
	CategoryMode    string     `json:"category_mode"`
	AddedLinks      int        `json:"added_links"`
	Updated         int        `json:"updated_items"`
	TaskID          int64      `json:"task_id"`
	TaskName        string     `json:"task_name"`
	Source          string     `json:"source"`
	CategoryID      int64      `json:"category_id"`
	CategoryName    string     `json:"category_name"`
	Pages           int        `json:"max_pages"`
	Kind            string     `json:"kind"`
	Queued          time.Time  `json:"queued_at"`
	ID              int64      `json:"id"`
	Entry           string     `json:"entry"`
	Trigger         string     `json:"trigger"`
	Status          string     `json:"status"`
	Page            int        `json:"page"`
	Added           int        `json:"added"`
	Duplicates      int        `json:"duplicates"`
	Failed          int        `json:"failed"`
	Errors          []string   `json:"errors"`
	Started         *time.Time `json:"started"`
	Finished        *time.Time `json:"finished"`
}
