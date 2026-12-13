package model

import "time"

type Task struct {
	CategoryMode string     `json:"category_mode"`
	ID           int64      `json:"id"`
	Name         string     `json:"name"`
	Source       string     `json:"source"`
	URL          string     `json:"entry_url"`
	CategoryID   int64      `json:"category_id"`
	Pages        int        `json:"max_pages"`
	Cron         string     `json:"cron"`
	Enabled      bool       `json:"schedule_enabled"`
	Remark       string     `json:"remark"`
	Created      time.Time  `json:"created_at"`
	Updated      time.Time  `json:"updated_at"`
	Next         *time.Time `json:"next_run"`
	Last         *time.Time `json:"last_run"`
}

type Category struct {
	Code        string    `json:"code"`
	ID          int64     `json:"id"`
	Name        string    `json:"name"`
	Color       string    `json:"color"`
	Order       int       `json:"sort_order"`
	Description string    `json:"description"`
	System      bool      `json:"is_system"`
	Tasks       int       `json:"tasks"`
	Items       int       `json:"items"`
	Updated     time.Time `json:"updated_at"`
}
