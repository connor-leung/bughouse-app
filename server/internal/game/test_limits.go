package game

import (
	"net"
	"net/http"
	"sync"
	"time"
)

// IPRateLimiter is a per-key token bucket limiter.
type IPRateLimiter struct {
	mu        sync.Mutex
	buckets   map[string]*bucket
	rate      float64 // tokens per second
	burst     float64
	now       func() time.Time
	lastSweep time.Time
}

type bucket struct {
	tokens float64
	last   time.Time
}

// NewIPRateLimiter allows `perMinute` requests per minute per key, with bursts
// up to `burst`.
func NewIPRateLimiter(perMinute, burst int) *IPRateLimiter {
	return &IPRateLimiter{
		buckets: make(map[string]*bucket),
		rate:    float64(perMinute) / 60,
		burst:   float64(burst),
		now:     time.Now,
	}
}

// Allow reports whether a request for key may proceed, consuming a token if so.
func (l *IPRateLimiter) Allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()
	l.sweep(now)

	b, ok := l.buckets[key]
	if !ok {
		b = &bucket{tokens: l.burst, last: now}
		l.buckets[key] = b
	} else {
		b.tokens += now.Sub(b.last).Seconds() * l.rate
		if b.tokens > l.burst {
			b.tokens = l.burst
		}
		b.last = now
	}
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

// sweep drops buckets that have fully refilled (equivalent to absent) so the
// map cannot grow without bound. Runs at most once per minute. Caller holds mu.
func (l *IPRateLimiter) sweep(now time.Time) {
	if now.Sub(l.lastSweep) < time.Minute {
		return
	}
	l.lastSweep = now
	for k, b := range l.buckets {
		if b.tokens+now.Sub(b.last).Seconds()*l.rate >= l.burst {
			delete(l.buckets, k)
		}
	}
}

func (l *IPRateLimiter) size() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.buckets)
}

// TestGameCap bounds the number of concurrently running bot test games.
type TestGameCap struct {
	mu     sync.Mutex
	max    int
	active int
}

func NewTestGameCap(max int) *TestGameCap {
	return &TestGameCap{max: max}
}

// TryAcquire takes a slot if one is free.
func (c *TestGameCap) TryAcquire() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.active >= c.max {
		return false
	}
	c.active++
	return true
}

// acquire takes a slot unconditionally (used for rematches, which require a
// connected human and so are not an abuse vector).
func (c *TestGameCap) acquire() {
	c.mu.Lock()
	c.active++
	c.mu.Unlock()
}

func (c *TestGameCap) Release() {
	c.mu.Lock()
	if c.active > 0 {
		c.active--
	}
	c.mu.Unlock()
}

// Active returns the number of slots in use.
func (c *TestGameCap) Active() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.active
}

// clientIP returns the caller's IP. Fly's proxy sets Fly-Client-IP (overwriting
// any client-supplied value); fall back to the socket address locally.
func clientIP(r *http.Request) string {
	if ip := r.Header.Get("Fly-Client-IP"); ip != "" {
		return ip
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
