package main

import (
	"testing"
	"time"
)

func TestLimiter(t *testing.T) {
	l := newLimiter(1, 2)
	now := time.Now()
	if !l.allow("a", now) || !l.allow("a", now) {
		t.Fatal("expected the burst to be allowed")
	}
	if l.allow("a", now) {
		t.Fatal("expected the third request to be limited")
	}
	if !l.allow("b", now) {
		t.Fatal("expected another client to be unaffected")
	}
	if !l.allow("a", now.Add(time.Second)) {
		t.Fatal("expected a token to be refilled")
	}
}
