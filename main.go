package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/redis/go-redis/v9"
)

const SessionCookieName = "session_id"

// SessionStore defines the interface for session storage operations
type SessionStore interface {
	Ping(ctx context.Context) error
	Get(ctx context.Context, key string) (string, error)
	Set(ctx context.Context, key string, value string, expiration time.Duration) error
}

// RedisStore implements SessionStore using go-redis
ttype RedisStore struct {
	client *redis.Client
}

func (r *RedisStore) Ping(ctx context.Context) error {
	return r.client.Ping(ctx).Err()
}

func (r *RedisStore) Get(ctx context.Context, key string) (string, error) {
	return r.client.Get(ctx, key).Result()
}

func (r *RedisStore) Set(ctx context.Context, key string, value string, expiration time.Duration) error {
	return r.client.Set(ctx, key, value, expiration).Err()
}

var store SessionStore

func initRedis() {
	rdb := redis.NewClient(&redis.Options{
		Addr:         "localhost:6379",
		Password:     "", // no password set
		DB:           0,  // use default DB
		DialTimeout:  2 * time.Second,
		ReadTimeout:  2 * time.Second,
		WriteTimeout: 2 * time.Second,
		MaxRetries:   2,
	})
	store = &RedisStore{client: rdb}
}

// SessionMiddleware enforces strict session verification and handles Redis disconnects/cache misses
func SessionMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(SessionCookieName)
		if err != nil {
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}

		sessionID := cookie.Value
		ctx := r.Context()

		// Connection health check (ping) before processing session lookups
		if err := store.Ping(ctx); err != nil {
			http.Error(w, "Service Unavailable", http.StatusServiceUnavailable)
			return
		}

		// Look up session in Redis
		_, err = store.Get(ctx, "session:"+sessionID)
		if err != nil {
			if errors.Is(err, redis.Nil) {
				// Key not found / expired: invalidate cookie and return 401
				invalidateCookie := &http.Cookie{
					Name:     SessionCookieName,
					Value:    "",
					Path:     "/",
					MaxAge:   -1,
					HttpOnly: true,
				}
				http.SetCookie(w, invalidateCookie)
				http.Error(w, "Unauthorized", http.StatusUnauthorized)
				return
			}
			// Other Redis error: fail-closed
			http.Error(w, "Service Unavailable", http.StatusServiceUnavailable)
			return
		}

		next.ServeHTTP(w, r)
	})
}

func loginHandler(w http.ResponseWriter, r *http.Request) {
	sessionID := "test-session-id"
	ctx := r.Context()

	err := store.Set(ctx, "session:"+sessionID, "user_data", 1*time.Hour)
	if err != nil {
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}

	cookie := &http.Cookie{
		Name:     SessionCookieName,
		Value:    sessionID,
		Path:     "/",
		MaxAge:   3600,
		HttpOnly: true,
	}
	http.SetCookie(w, cookie)
	w.Write([]byte("Logged in"))
}

func protectedHandler(w http.ResponseWriter, r *http.Request) {
	w.Write([]byte("Access granted"))
}

func main() {
	initRedis()

	r := chi.NewRouter()
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)

	r.Post("/login", loginHandler)
	r.Group(func(r chi.Router) {
		r.Use(SessionMiddleware)
		r.Get("/protected", protectedHandler)
	})

	fmt.Println("Starting server on :8080")
	http.ListenAndServe(":8080", r)
}
