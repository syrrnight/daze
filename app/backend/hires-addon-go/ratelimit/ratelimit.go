package ratelimit

import (
	"context"
	"sync"
	"time"
)

type SlidingWindow struct {
	mu sync.Mutex
	limit int
	events map[string][]time.Time
}
func NewSlidingWindow(limitPerMinute int)*SlidingWindow {
	if limitPerMinute<0{limitPerMinute=0}
	return &SlidingWindow{limit:limitPerMinute,events:make(map[string][]time.Time)}
}
// Hit permits the request and returns (true, 0), or rejects it and returns
// (false, retry-after seconds). A zero limit disables rate limiting.
func (l *SlidingWindow) Hit(key string)(bool,int) {
	if l.limit==0{return true,0}
	now:=time.Now();cutoff:=now.Add(-time.Minute)
	l.mu.Lock();defer l.mu.Unlock()
	events:=l.events[key];first:=0
	for first<len(events)&&!events[first].After(cutoff){first++}
	events=events[first:]
	if len(events)>=l.limit {l.events[key]=events;retry:=int(time.Until(events[0].Add(time.Minute)).Seconds());if retry<1{retry=1};return false,retry}
	events=append(events,now);l.events[key]=events
	if len(l.events)>10000 {for k,v:=range l.events{if len(v)==0||!v[len(v)-1].After(cutoff){delete(l.events,k)}}}
	return true,0
}

type TokenBucket struct {
	mu sync.Mutex
	rate float64
	capacity float64
	tokens float64
	updated time.Time
}
func NewTokenBucket(ratePerSecond float64,burst int)*TokenBucket {
	if ratePerSecond<0{ratePerSecond=0};if burst<1{burst=1}
	now:=time.Now()
	return &TokenBucket{rate:ratePerSecond,capacity:float64(burst),tokens:float64(burst),updated:now}
}
// Acquire waits until the requested tokens are available. A non-positive rate
// disables throttling. Cancellation interrupts the wait without consuming tokens.
func (b *TokenBucket) Acquire(ctx context.Context,tokens float64)error {
	if b.rate<=0||tokens<=0{return nil}
	if tokens>b.capacity {tokens=b.capacity}
	b.mu.Lock();defer b.mu.Unlock()
	for {
		now:=time.Now();b.tokens+=now.Sub(b.updated).Seconds()*b.rate;if b.tokens>b.capacity{b.tokens=b.capacity};b.updated=now
		if b.tokens>=tokens {b.tokens-=tokens;return nil}
		wait:=time.Duration((tokens-b.tokens)/b.rate*float64(time.Second))
		timer:=time.NewTimer(wait)
		select {case <-ctx.Done():if !timer.Stop(){select{case <-timer.C:default:}};return ctx.Err();case <-timer.C:}
	}
}
