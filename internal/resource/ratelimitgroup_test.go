package resource

import (
	"testing"
	"time"

	"github.com/DarkIntaqt/cosmic-radiance/internal/request"
)

func TestNextAvailable(t *testing.T) {
	now := time.Unix(100, 0)
	window := &RateLimit{Limit: 4, Current: 4, Window: 8 * time.Second, LastRefill: now}
	groups := RateLimitGroupSlice{
		{
			PlatformLimits: &RateLimitCategory{LockedUntil: now.Add(12 * time.Second)},
			MethodLimits:   &RateLimitCategory{},
		},
		{
			PlatformLimits: &RateLimitCategory{RateLimits: []*RateLimit{window}},
			MethodLimits:   &RateLimitCategory{LockedUntil: now.Add(5 * time.Second)},
		},
	}
	check := func(priority request.Priority, delay time.Duration) {
		t.Helper()
		before := *window
		if got := NextAvailable(groups, now, priority); !got.Equal(now.Add(delay)) {
			t.Errorf("next available in %v, want %v", got.Sub(now), delay)
		}
		if *window != before {
			t.Fatal("checking availability changed the rate limit")
		}
	}

	check(request.NormalPriority, 8*time.Second) // Second key refills first.
	check(request.HighPriority, 8*time.Second)
	window.Current = 3
	check(request.NormalPriority, 5*time.Second) // Method lock outlasts pacing.
	groups[1].MethodLimits.LockedUntil = time.Time{}
	check(request.NormalPriority, 4*time.Second)
	check(request.HighPriority, 0)
	window.LastRefill = now.Add(-5 * time.Second)
	check(request.NormalPriority, 0)
	window.Limit = 0
	check(request.NormalPriority, 12*time.Second)
	groups = nil
	check(request.NormalPriority, time.Second)
}

func TestNextAvailableRoundsUpToPacingBoundary(t *testing.T) {
	now := time.Unix(100, 0)
	for _, limit := range []*RateLimit{
		{Limit: 3, Current: 2, Window: time.Second, LastRefill: now},   // Fractional nanosecond.
		{Limit: 50, Current: 30, Window: time.Second, LastRefill: now}, // Floating-point rounding at 580 ms.
	} {
		group := &RateLimitGroup{
			PlatformLimits: &RateLimitCategory{},
			MethodLimits:   &RateLimitCategory{RateLimits: []*RateLimit{limit}},
		}
		next := NextAvailable(RateLimitGroupSlice{group}, now, request.NormalPriority)
		if group.TryAllow(next.Add(-time.Nanosecond), request.NormalPriority) {
			t.Fatalf("limit %d: already allowed before the predicted time", limit.Limit)
		}
		if !group.TryAllow(next, request.NormalPriority) {
			t.Fatalf("limit %d: still blocked at the predicted time", limit.Limit)
		}
	}
}
