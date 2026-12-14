package domain

import "errors"

var (
	ErrForbidden         = errors.New("not allowed")
	ErrInvalidTransition = errors.New("the source is not in a state that allows this")
	ErrReasonRequired    = errors.New("a reason is required")
)

// ReviewStatus is the editorial decision, independent of media processing.
type ReviewStatus string

const (
	ReviewPending   ReviewStatus = "pending_review"
	ReviewApproved  ReviewStatus = "approved"
	ReviewRejected  ReviewStatus = "rejected"
	ReviewTakenDown ReviewStatus = "taken_down"
)

// reviewFrom lists what each decision may replace. Admins can reverse a
// decision, otherwise one mistake would block that episode for the provider.
var reviewFrom = map[ReviewStatus][]ReviewStatus{
	ReviewApproved:  {ReviewPending, ReviewRejected, ReviewTakenDown},
	ReviewRejected:  {ReviewPending},
	ReviewTakenDown: {ReviewApproved},
}

// ReviewFrom returns the states a source may be in to move to the given one.
func ReviewFrom(to ReviewStatus) []ReviewStatus { return reviewFrom[to] }

func (s ReviewStatus) Valid() bool {
	return s == ReviewPending || s == ReviewApproved || s == ReviewRejected || s == ReviewTakenDown
}

// Visible reports whether viewers may see the source.
func (s *Source) Visible() bool {
	return s.Status == StatusReady && s.ReviewStatus == ReviewApproved
}
