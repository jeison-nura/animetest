package domain

import "time"

type ActivityItem struct {
	ID     int64  `json:"id"`
	Title  string `json:"title"`
	Ep     string `json:"ep"`
	Rating int    `json:"rating"`
	Color  string `json:"color"`
	Date   string `json:"date"`
}

// Notification says that an episode or chapter of a followed title can be viewed.
type Notification struct {
	CatalogID int64     `json:"catalogId"`
	Kind      string    `json:"kind"` // "episode" or "chapter"
	Number    float64   `json:"number"`
	CreatedAt time.Time `json:"createdAt"`
}
