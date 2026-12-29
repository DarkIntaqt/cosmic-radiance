package queue

import (
	"time"

	"github.com/DarkIntaqt/cosmic-radiance/internal/request"
	"github.com/DarkIntaqt/cosmic-radiance/internal/resource"
)

// Enqueue returns nil on success or the next estimated dispatch time if full.
func (rb *RingBuffer) Enqueue(req *request.Request) *time.Time {
	now := time.Now()
	if rb.size == rb.count && rb.purge(now) == 0 {
		var groups resource.RateLimitGroupSlice
		if rb.Limits != nil {
			groups = *rb.Limits
		}
		tryAgain := resource.NextAvailable(groups, now, rb.Priority)
		return &tryAgain
	}

	// Enqueue new request at the tail, then progress tail
	rb.entries[rb.tail] = req
	rb.tail = (rb.tail + 1) % rb.size
	rb.count++

	// nil is returned if the enqueue was successful
	return nil
}
