package domain

type ListStatus string

const (
	StatusInProgress ListStatus = "inProgress"
	StatusCompleted  ListStatus = "completed"
	StatusPlanned    ListStatus = "planned"
	StatusDropped    ListStatus = "dropped"
)

type ListEntry struct {
	CatalogID int64      `json:"-"`
	Kind      string     `json:"-"`
	Status    ListStatus `json:"-"`
}
