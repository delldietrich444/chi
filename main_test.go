package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

type MockStore struct {
	pingErr error
	getVal  string
	getErr  error
	setErr  error
}

func (m *MockStore) Ping(ctx context.Context) error {
	return m.pingErr
}

func (m *MockStore) Get(ctx context.Context, key string) (string, error) {
	return m.getVal, m.getErr
}

func (m *MockStore) Set(ctx context.Context, key string, value string, expiration time.Duration) error {
	return m.setErr
}

func TestSession_RedisDisconnect_FailClosed(t *testing.T) {
	// Mock a Redis connection failure
	mock := &MockStore{
		pingErr: errors.New("connection refused"),
	}
	store = mock

	req := httptest.NewRequest("GET", "/protected", nil)
	req.AddCookie(&http.Cookie{Name: SessionCookieName, Value: "some-session-id"})
	rr := httptest.NewRecorder()

	handler := SessionMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("OK"))
	}))

	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusServiceUnavailable {
		t.Errorf("expected status 503 Service Unavailable, got %d", rr.Code)
	}
}

func TestSession_RedisReconnect_InvalidatesStaleCookie(t *testing.T) {
	// Mock a scenario where Redis reconnects (Ping succeeds) but the session key is missing (Get returns redis.Nil)
	mock := &MockStore{
		pingErr: nil,
		getErr:  redis.Nil,
	}
	store = mock

	req := httptest.NewRequest("GET", "/protected", nil)
	req.AddCookie(&http.Cookie{Name: SessionCookieName, Value: "stale-session-id"})
	rr := httptest.NewRecorder()

	handler := SessionMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("OK"))
	}))

	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusUnauthorized {
		t.Errorf("expected status 401 Unauthorized, got %d", rr.Code)
	}

	// Check if Set-Cookie header invalidates the cookie
	cookies := rr.Result().Cookies()
	var foundInvalidated bool
	for _, cookie := range cookies {
		if cookie.Name == SessionCookieName && cookie.MaxAge < 0 {
			foundInvalidated = true
			break
		}
	}

	if !foundInvalidated {
		t.Error("expected Set-Cookie header invalidating the session cookie, but none was found")
	}
}

func TestSession_Success(t *testing.T) {
	mock := &MockStore{
		pingErr: nil,
		getVal:  "user_data",
		getErr:  nil,
	}
	store = mock

	req := httptest.NewRequest("GET", "/protected", nil)
	req.AddCookie(&http.Cookie{Name: SessionCookieName, Value: "valid-session-id"})
	rr := httptest.NewRecorder()

	handler := SessionMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("OK"))
	}))

	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected status 200 OK, got %d", rr.Code)
	}

	if rr.Body.String() != "OK" {
		t.Errorf("expected body 'OK', got %q", rr.Body.String())
	}
}
