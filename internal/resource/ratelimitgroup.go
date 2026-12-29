package resource

import (
	"math"
	"time"

	"github.com/DarkIntaqt/cosmic-radiance/configs"
	"github.com/DarkIntaqt/cosmic-radiance/internal/request"
)

type RateLimitGroupSlice = []*RateLimitGroup

type RateLimitGroup struct {
	PlatformLimits *RateLimitCategory
	MethodLimits   *RateLimitCategory
	KeyId          int
	LastUpdated    time.Time
	PeakCapacity   int64
	// TotalRequests  int64 // counter of total requests for analytics
}

// NeedsUpdate returns whether a rate limit group needs to update its limits
func (rlg *RateLimitGroup) NeedsUpdate(now time.Time) bool {
	// Update limits every five minutes
	needsUpdate := rlg.LastUpdated.Before(now.Add(-configs.RATELIMIT_UPDATE_INTERVAL))

	if needsUpdate {
		rlg.LastUpdated = rlg.LastUpdated.Add(configs.UPDATE_GRATUITY)
	}

	return needsUpdate
}

// NextAvailable estimates the first time any key can send a request without
// consuming quota. Each key must satisfy all its platform and method limits.
func NextAvailable(groups RateLimitGroupSlice, now time.Time, priority request.Priority) time.Time {
	var earliest time.Time
	for _, group := range groups {
		next := group.nextAvailable(now, priority)
		if !next.IsZero() && (earliest.IsZero() || next.Before(earliest)) {
			earliest = next
		}
	}
	if earliest.IsZero() {
		// No key with a known positive capacity. Keep the short retry fallback.
		return now.Add(time.Second)
	}
	return earliest
}

func (rlg *RateLimitGroup) nextAvailable(now time.Time, priority request.Priority) time.Time {
	next := now
	for _, category := range []*RateLimitCategory{rlg.PlatformLimits, rlg.MethodLimits} {
		if category.LockedUntil.After(next) {
			next = category.LockedUntil
		}
		for _, limit := range category.RateLimits {
			var delay time.Duration
			switch {
			case limit.Limit <= 0:
				return time.Time{}
			case limit.Current >= limit.Limit:
				delay = limit.Window
			case priority == request.NormalPriority && limit.Current > 1:
				// Invert TryAllow's pacing rule, which includes one extra request.
				delay = time.Duration(math.Ceil(float64(limit.Current-1) * float64(limit.Window) / float64(limit.Limit)))
				// Floating-point rounding can leave the exact boundary just below the threshold.
				if !limit.withinPace(delay) {
					delay += time.Nanosecond
				}
			default:
				continue
			}
			if ready := limit.LastRefill.Add(delay); ready.After(next) {
				next = ready
			}
		}
	}
	return next
}

func (rl *RateLimit) withinPace(elapsed time.Duration) bool {
	idealAllowed := int(math.Min(float64(elapsed)/float64(rl.Window)*float64(rl.Limit)+1, float64(rl.Limit)))
	return rl.Current <= idealAllowed
}

/*
Tries to allow a request through the rate limit.
If the request is allowed, it consumes the available quota.
*/
func (rlg *RateLimitGroup) TryAllow(now time.Time, priority request.Priority) bool {
	if rlg.PlatformLimits.LockedUntil.After(now) || rlg.MethodLimits.LockedUntil.After(now) {
		return false
	}

	// Loop through all available limits
	for i := range rlg.PlatformLimits.RateLimits {
		rl := rlg.PlatformLimits.RateLimits[i]

		if rl.Current >= rl.Limit {
			return false
		}

		if priority == request.NormalPriority && !rl.withinPace(now.Sub(rl.LastRefill)) {
			return false
		}
	}

	for i := range rlg.MethodLimits.RateLimits {
		rl := rlg.MethodLimits.RateLimits[i]

		if rl.Current >= rl.Limit {
			return false
		}

		if priority == request.NormalPriority && !rl.withinPace(now.Sub(rl.LastRefill)) {
			return false
		}
	}

	// If all is set, consume all available limits
	for i := range rlg.PlatformLimits.RateLimits {
		rl := rlg.PlatformLimits.RateLimits[i]
		if rl.Current == 0 {
			rl.LastRefill = now
		}
		rl.Current++
	}

	for i := range rlg.MethodLimits.RateLimits {
		rl := rlg.MethodLimits.RateLimits[i]
		if rl.Current == 0 {
			rl.LastRefill = now
		}
		rl.Current++
	}

	// Increase total request amount for that endpoint
	// rlg.TotalRequests++

	return true
}

// Refund is the inverse function of TryAllow and decreases the currently used rate limit by one
func (rlg *RateLimitGroup) Refund(now time.Time) {
	// Decrease all limits by one only if still within the same window
	for i := range rlg.PlatformLimits.RateLimits {
		rl := rlg.PlatformLimits.RateLimits[i]
		if rl.Current > 0 && rl.LastRefill.Add(rl.Window).After(now) {
			rl.Current--
		}
	}

	for i := range rlg.MethodLimits.RateLimits {
		rl := rlg.MethodLimits.RateLimits[i]
		if rl.Current > 0 && rl.LastRefill.Add(rl.Window).After(now) {
			rl.Current--
		}
	}
}
