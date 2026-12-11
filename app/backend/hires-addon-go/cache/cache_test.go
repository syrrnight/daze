package cache

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)
func TestTTLCacheExpiresAndEvictsLRU(t *testing.T) {
	c:=NewTTL[string,int](2,35*time.Millisecond)
	c.Set("a",1);c.Set("b",2)
	if v,ok:=c.Get("a");!ok||v!=1{t.Fatal(v,ok)}
	c.Set("c",3)
	if _,ok:=c.Get("b");ok{t.Fatal("least recently used entry was not evicted")}
	if v,ok:=c.Get("a");!ok||v!=1{t.Fatal(v,ok)}
	time.Sleep(45*time.Millisecond)
	if _,ok:=c.Get("a");ok{t.Fatal("expired entry was returned")}
}
func TestSingleFlightRunsFactoryOnce(t *testing.T) {
	c:=NewSingleFlight[string,int](20,time.Minute)
	var calls atomic.Int32
	const n=20
	start:=make(chan struct{});var wg sync.WaitGroup
	errs:=make(chan error,n)
	for i:=0;i<n;i++ {wg.Add(1);go func(){defer wg.Done();<-start;v,_,err:=c.GetOrCreate(context.Background(),"same",func(context.Context)(int,error){calls.Add(1);time.Sleep(20*time.Millisecond);return 42,nil});if err==nil&&v!=42{err=errors.New("wrong value")};errs<-err}()}
	close(start);wg.Wait();close(errs)
	for err:=range errs{if err!=nil{t.Fatal(err)}}
	if calls.Load()!=1{t.Fatalf("factory calls=%d",calls.Load())}
}
func TestSingleFlightDoesNotCacheErrors(t *testing.T) {
	c:=NewSingleFlight[string,int](5,time.Minute);want:=errors.New("upstream")
	_,_,err:=c.GetOrCreate(context.Background(),"x",func(context.Context)(int,error){return 0,want})
	if !errors.Is(err,want){t.Fatal(err)}
	v,cached,err:=c.GetOrCreate(context.Background(),"x",func(context.Context)(int,error){return 7,nil})
	if err!=nil||cached||v!=7{t.Fatalf("%d %v %v",v,cached,err)}
}
func TestSingleFlightWaiterCanCancel(t *testing.T) {
	c:=NewSingleFlight[string,int](5,time.Minute)
	entered:=make(chan struct{});release:=make(chan struct{})
	done:=make(chan struct{})
	go func(){defer close(done);_,_,_=c.GetOrCreate(context.Background(),"x",func(context.Context)(int,error){close(entered);<-release;return 1,nil})}()
	<-entered
	ctx,cancel:=context.WithCancel(context.Background());cancel()
	if _,_,err:=c.GetOrCreate(ctx,"x",func(context.Context)(int,error){return 2,nil});!errors.Is(err,context.Canceled){t.Fatal(err)}
	close(release);<-done
}
