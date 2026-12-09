package main

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestAcquireRefusesWhenTheQueueIsFull(t *testing.T) {
	s := &server{slots: make(chan struct{}, 1), maxQueue: 1}
	if err := s.acquire(context.Background()); err != nil { // takes the only slot
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- s.acquire(context.Background()) }() // waits: the queue has room for one
	for i := 0; i < 200 && s.waiting.Load() == 0; i++ {
		time.Sleep(5 * time.Millisecond)
	}
	if got := s.acquire(context.Background()); !errors.Is(got, errBusy) {
		t.Fatalf("third caller: want errBusy, got %v", got)
	}
	<-s.slots // the first caller finishes; the waiter gets the slot
	if err := <-done; err != nil {
		t.Fatalf("waiter: %v", err)
	}
	if s.waiting.Load() != 0 {
		t.Fatalf("waiting counter left at %d", s.waiting.Load())
	}
}

func TestAcquireGivesUpWhenTheCallerGoesAway(t *testing.T) {
	s := &server{slots: make(chan struct{}, 1), maxQueue: 4}
	_ = s.acquire(context.Background())
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if err := s.acquire(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("want deadline exceeded, got %v", err)
	}
	if s.waiting.Load() != 0 {
		t.Fatalf("waiting counter left at %d", s.waiting.Load())
	}
}

func TestZeroQueueNeverWaits(t *testing.T) {
	s := &server{slots: make(chan struct{}, 1), maxQueue: 0}
	_ = s.acquire(context.Background())
	if err := s.acquire(context.Background()); !errors.Is(err, errBusy) {
		t.Fatalf("want errBusy, got %v", err)
	}
}
