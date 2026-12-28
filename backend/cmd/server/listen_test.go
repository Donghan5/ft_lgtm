package main

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

// TestListenEndsRequestsBeforeItReturns covers rules/clean-code.md R5: the caller closes what the requests use.
func TestListenEndsRequestsBeforeItReturns(t *testing.T) {
	entered := make(chan struct{})
	var ended atomic.Bool
	handler := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		close(entered)
		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
		}
		time.Sleep(50 * time.Millisecond)
		ended.Store(true)
	})
	endpoint := unreachableEndpoint(t)
	server := &http.Server{Addr: strings.TrimPrefix(endpoint, "http://"), Handler: handler, ReadHeaderTimeout: time.Second}
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	listened := make(chan error, 1)
	go func() { listened <- listen(ctx, server, 20*time.Millisecond) }()
	client, stopClient := context.WithCancel(t.Context())
	requested := make(chan struct{})
	defer func() {
		stopClient()
		<-requested
	}()
	go func() {
		defer close(requested)
		getWhenServed(client, t, endpoint)
	}()
	select {
	case <-entered:
	case err := <-listened:
		t.Fatalf("listen() before the request = %v", err)
	case <-requested:
		t.Fatal("the request ended before it reached the handler")
	}
	stop()
	if err := <-listened; err == nil {
		t.Error("listen() = nil; want the missed shutdown bound reported")
	}
	if !ended.Load() {
		t.Error("listen() returned while a request was in progress")
	}
}

func getWhenServed(ctx context.Context, t *testing.T, endpoint string) {
	t.Helper()
	for ctx.Err() == nil {
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			t.Error(err)
			return
		}
		response, err := http.DefaultClient.Do(request)
		if err == nil {
			if err := response.Body.Close(); err != nil {
				t.Error(err)
			}
			return
		}
		if !errors.Is(err, syscall.ECONNREFUSED) {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
}
