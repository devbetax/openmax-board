package common

import (
	"log"
	"sync"
	"time"
)

// RateLimiter — sliding window rate limiter по IP.
type RateLimiter struct {
	mu            sync.Mutex
	maxAttempts   int
	windowSeconds int
	attempts      map[string][]time.Time
	logger        *log.Logger
}

// NewRateLimiter — конструктор с дефолтами как в Python.
func NewRateLimiter(maxAttempts, windowSeconds int) *RateLimiter {
	if maxAttempts <= 0 {
		maxAttempts = 5
	}
	if windowSeconds <= 0 {
		windowSeconds = 60
	}
	return &RateLimiter{
		maxAttempts:   maxAttempts,
		windowSeconds: windowSeconds,
		attempts:      make(map[string][]time.Time),
		logger:        log.Default(),
	}
}

// IsAllowed — аналог is_allowed.
func (r *RateLimiter) IsAllowed(ip string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	now := time.Now()
	cutoff := now.Add(-time.Duration(r.windowSeconds) * time.Second)

	// Чистим старые записи
	entries := r.attempts[ip]
	active := entries[:0]
	for _, t := range entries {
		if t.After(cutoff) {
			active = append(active, t)
		}
	}

	if len(active) >= r.maxAttempts {
		r.logger.Printf("request limit exceeded for %s: %d/%d",
			ip, len(active), r.maxAttempts)
		r.attempts[ip] = active
		return false
	}

	r.attempts[ip] = append(active, now)
	return true
}

// Remaining — аналог remaining.
func (r *RateLimiter) Remaining(ip string) int {
	r.mu.Lock()
	defer r.mu.Unlock()

	now := time.Now()
	cutoff := now.Add(-time.Duration(r.windowSeconds) * time.Second)

	count := 0
	for _, t := range r.attempts[ip] {
		if t.After(cutoff) {
			count++
		}
	}

	remaining := r.maxAttempts - count
	if remaining < 0 {
		return 0
	}
	return remaining
}

// RetryAfter — аналог retry_after.
func (r *RateLimiter) RetryAfter(ip string) int {
	r.mu.Lock()
	defer r.mu.Unlock()

	now := time.Now()
	cutoff := now.Add(-time.Duration(r.windowSeconds) * time.Second)

	var active []time.Time
	for _, t := range r.attempts[ip] {
		if t.After(cutoff) {
			active = append(active, t)
		}
	}

	if len(active) < r.maxAttempts {
		return 0
	}

	// Ищем самый старый таймстамп
	oldest := active[0]
	for _, t := range active[1:] {
		if t.Before(oldest) {
			oldest = t
		}
	}

	// Аналог int(oldest + window - now) + 1
	diff := int(oldest.Add(time.Duration(r.windowSeconds) * time.Second).Sub(now).Seconds())
	if diff < 0 {
		diff = 0
	}
	return diff + 1
}

