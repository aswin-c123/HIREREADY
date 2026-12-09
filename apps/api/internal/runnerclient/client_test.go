package runnerclient

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestBusyRunnerIsATypedError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) }))
	defer srv.Close()
	_, err := New(srv.URL).Execute(context.Background(), Request{Mode: "run", Code: "x"})
	if !errors.Is(err, ErrBusy) {
		t.Fatalf("want ErrBusy, got %v", err)
	}
}

func TestOtherFailuresAreNotBusy(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusInternalServerError) }))
	defer srv.Close()
	_, err := New(srv.URL).Execute(context.Background(), Request{Mode: "run", Code: "x"})
	if err == nil || errors.Is(err, ErrBusy) {
		t.Fatalf("want a plain error, got %v", err)
	}
}
