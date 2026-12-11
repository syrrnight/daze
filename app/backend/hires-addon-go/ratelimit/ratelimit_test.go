package ratelimit

import (
	"context"
	"testing"
	"time"
)
func TestSlidingWindowLimitAndDisable(t *testing.T) {
	l:=NewSlidingWindow(2)
	if ok,_:=l.Hit("client");!ok{t.Fatal("first denied")}
	if ok,_:=l.Hit("client");!ok{t.Fatal("second denied")}
	if ok,retry:=l.Hit("client");ok||retry<1{t.Fatalf("third result %v %d",ok,retry)}
	if ok,_:=NewSlidingWindow(0).Hit("any");!ok{t.Fatal("zero limit should disable limiter")}
}
func TestTokenBucketStartsWithBurstAndHonorsCancel(t *testing.T) {
	b:=NewTokenBucket(20,1)
	if err:=b.Acquire(context.Background(),1);err!=nil{t.Fatal(err)}
	ctx,cancel:=context.WithCancel(context.Background());cancel()
	if err:=b.Acquire(ctx,1);err==nil{t.Fatal("expected cancellation")}
}
func TestTokenBucketRefills(t *testing.T) {
	b:=NewTokenBucket(100,1)
	if err:=b.Acquire(context.Background(),1);err!=nil{t.Fatal(err)}
	ctx,cancel:=context.WithTimeout(context.Background(),time.Second);defer cancel()
	if err:=b.Acquire(ctx,1);err!=nil{t.Fatal(err)}
}
