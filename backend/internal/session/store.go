package session

import (
	"net/url"
	"strconv"
	"sync"
	"time"
)

type Session struct {
	ID       string
	Title    string
	Duration float64
	Video    Track
	Audio    Track
	Expires  time.Time
}

type Store struct {
	mu sync.Mutex
	m  map[string]Session
}

func NewStore() *Store {
	return &Store{m: map[string]Session{}}
}

func (s *Store) Put(sess Session) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.evict(time.Now())
	s.m[sess.ID] = sess
}

func (s *Store) Get(id string) (Session, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.m[id]
	if !ok {
		return Session{}, false
	}
	if !sess.Expires.IsZero() && time.Now().After(sess.Expires) {
		delete(s.m, id)
		return Session{}, false
	}
	return sess, true
}

func (s *Store) evict(now time.Time) {
	for id, sess := range s.m {
		if !sess.Expires.IsZero() && now.After(sess.Expires) {
			delete(s.m, id)
		}
	}
}

func ExpiresAt(videoURL, audioURL string, now time.Time) time.Time {
	exp := now.Add(5 * time.Hour)
	for _, raw := range []string{videoURL, audioURL} {
		parsed, err := url.Parse(raw)
		if err != nil {
			continue
		}
		seconds := parsed.Query().Get("expire")
		if seconds == "" {
			continue
		}
		unix, err := strconv.ParseInt(seconds, 10, 64)
		if err != nil {
			continue
		}
		when := time.Unix(unix, 0)
		if when.Before(exp) {
			exp = when
		}
	}
	return exp
}
