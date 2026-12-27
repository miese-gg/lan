package api

import (
	"math"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"
)

// limiter allows each key a burst of attempts, which refill at a steady rate. It lives in
// memory, so a restart resets it.
type limiter struct {
	burst  float64
	refill time.Duration // time for one more attempt

	mutex    sync.Mutex
	attempts map[string]attempts
}

type attempts struct {
	left    float64
	updated time.Time
}

func newLimiter(burst int, refill time.Duration) *limiter {
	return &limiter{burst: float64(burst), refill: refill, attempts: map[string]attempts{}}
}

// take uses one attempt. Without any left, it returns how long to wait.
func (l *limiter) take(key string, now time.Time) (wait time.Duration) {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	current := func(entry attempts) float64 {
		refilled := float64(max(0, now.Sub(entry.updated))) / float64(l.refill)
		return min(l.burst, entry.left+refilled)
	}
	left := l.burst
	if entry, known := l.attempts[key]; known {
		left = current(entry)
	} else if len(l.attempts) >= 1000 {
		for other, entry := range l.attempts {
			if current(entry) >= l.burst {
				delete(l.attempts, other)
			}
		}
	}
	if left < 1 {
		l.attempts[key] = attempts{left, now}
		return time.Duration((1 - left) * float64(l.refill))
	}
	l.attempts[key] = attempts{left - 1, now}
	return 0
}

// limited answers 429 to an address that makes too many attempts.
func (s *server) limited(limit *limiter, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		address, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			address = r.RemoteAddr
		}
		if wait := limit.take(address, s.now()); wait > 0 {
			w.Header().Set("Retry-After", strconv.Itoa(max(1, int(math.Ceil(wait.Seconds())))))
			s.writeError(w, http.StatusTooManyRequests, "rate_limited")
			return
		}
		next(w, r)
	}
}
