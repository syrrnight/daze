package cache

import (
	"container/list"
	"context"
	"sync"
	"time"
)

type entry[K comparable,V any] struct { key K; value V; expires time.Time }
type TTL[K comparable,V any] struct {
	mu sync.Mutex
	max int
	ttl time.Duration
	items map[K]*list.Element
	order *list.List
}
func NewTTL[K comparable,V any](maxEntries int, ttl time.Duration)*TTL[K,V] {
	return &TTL[K,V]{max:maxEntries,ttl:ttl,items:make(map[K]*list.Element),order:list.New()}
}
func (c *TTL[K,V]) Get(key K)(V,bool) {
	c.mu.Lock();defer c.mu.Unlock()
	var zero V
	el:=c.items[key];if el==nil{return zero,false}
	e:=el.Value.(*entry[K,V])
	if c.ttl<=0||!time.Now().Before(e.expires){delete(c.items,key);c.order.Remove(el);return zero,false}
	c.order.MoveToBack(el);return e.value,true
}
func (c *TTL[K,V]) Set(key K,value V) {
	c.mu.Lock();defer c.mu.Unlock()
	if c.max<=0||c.ttl<=0{return}
	if el:=c.items[key];el!=nil { e:=el.Value.(*entry[K,V]);e.value=value;e.expires=time.Now().Add(c.ttl);c.order.MoveToBack(el);return }
	e:=&entry[K,V]{key:key,value:value,expires:time.Now().Add(c.ttl)}
	c.items[key]=c.order.PushBack(e)
	for c.order.Len()>c.max {front:=c.order.Front();delete(c.items,front.Value.(*entry[K,V]).key);c.order.Remove(front)}
}
func (c *TTL[K,V]) Clear(){c.mu.Lock();defer c.mu.Unlock();c.items=make(map[K]*list.Element);c.order.Init()}
func (c *TTL[K,V]) Len()int {c.mu.Lock();defer c.mu.Unlock();return c.order.Len()}

type flight[V any] struct { done chan struct{}; value V; err error }
type SingleFlight[K comparable,V any] struct {
	cache *TTL[K,V]
	mu sync.Mutex
	flights map[K]*flight[V]
}
func NewSingleFlight[K comparable,V any](maxEntries int,ttl time.Duration)*SingleFlight[K,V] {
	return &SingleFlight[K,V]{cache:NewTTL[K,V](maxEntries,ttl),flights:make(map[K]*flight[V])}
}
func (c *SingleFlight[K,V]) Get(key K)(V,bool){return c.cache.Get(key)}
func (c *SingleFlight[K,V]) Clear(){c.cache.Clear()}
func (c *SingleFlight[K,V]) GetOrCreate(ctx context.Context,key K,factory func(context.Context)(V,error))(V,bool,error) {
	if v,ok:=c.cache.Get(key);ok{return v,true,nil}
	c.mu.Lock()
	if f:=c.flights[key];f!=nil {
		c.mu.Unlock()
		select {
		case <-ctx.Done():var zero V;return zero,false,ctx.Err()
		case <-f.done:
			if f.err!=nil {var zero V;return zero,false,f.err}
			if v,ok:=c.cache.Get(key);ok{return v,true,nil}
			return f.value,true,nil
		}
	}
	f:=&flight[V]{done:make(chan struct{})};c.flights[key]=f;c.mu.Unlock()
	value,err:=factory(ctx)
	if err==nil {c.cache.Set(key,value)}
	c.mu.Lock();f.value=value;f.err=err;delete(c.flights,key);close(f.done);c.mu.Unlock()
	return value,false,err
}
