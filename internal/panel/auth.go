// SPDX-License-Identifier: AGPL-3.0-or-later

package panel

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"net"
	"net/http"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
)

const (
	cookieName = "novra_panel"
	// sessionLife is how long a sign-in lasts without being used.
	sessionLife = 7 * 24 * time.Hour
	// failuresAllowed is how many wrong passwords from one address are
	// let by before it waits; each one after doubles the wait.
	failuresAllowed = 5
	firstWait       = 30 * time.Second
	longestWait     = 15 * time.Minute
)

// signIns keeps who is signed in, and who tried and failed lately.
type signIns struct {
	mu       sync.Mutex
	sessions map[string]signIn
	failed   map[string]*failures
	now      func() time.Time
}

type signIn struct {
	until time.Time
	// who signed in: "" the panel's owner, else a reseller's ID.
	who string
	// hash is the password's hash it was made under: a new password ends
	// every sign-in made with the old one.
	hash string
}

type failures struct {
	count int
	until time.Time
	last  time.Time
}

func newSignIns() *signIns {
	return &signIns{sessions: map[string]signIn{}, failed: map[string]*failures{}, now: time.Now}
}

// waitFor is how long the address must wait before it may try again.
func (s *signIns) waitFor(addr string) time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	f := s.failed[addr]
	if f == nil {
		return 0
	}
	return max(0, f.until.Sub(s.now()))
}

func (s *signIns) fail(addr string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	f := s.failed[addr]
	if f == nil || now.Sub(f.last) > longestWait*2 {
		f = &failures{}
		s.failed[addr] = f
	}
	f.count++
	f.last = now
	if f.count >= failuresAllowed {
		wait := firstWait << min(f.count-failuresAllowed, 10)
		f.until = now.Add(min(wait, longestWait))
	}
	// What is old is forgotten, so the map does not grow without end.
	if len(s.failed) > 4096 {
		for a, o := range s.failed {
			if now.Sub(o.last) > longestWait*2 {
				delete(s.failed, a)
			}
		}
	}
}

func (s *signIns) succeed(addr, who, hash string) string {
	b := make([]byte, 32)
	rand.Read(b)
	token := hex.EncodeToString(b)
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.failed, addr)
	now := s.now()
	for t, si := range s.sessions {
		if now.After(si.until) {
			delete(s.sessions, t)
		}
	}
	s.sessions[token] = signIn{until: now.Add(sessionLife), who: who, hash: hash}
	return token
}

// check says who token is the sign-in of, if it holds: made under the
// password whose hash hashOf says they have now, by someone who may
// still sign in. It makes it last longer.
func (s *signIns) check(token string, hashOf func(who string) (string, bool)) (string, bool) {
	s.mu.Lock()
	si, ok := s.sessions[token]
	s.mu.Unlock()
	now := s.now()
	if !ok || now.After(si.until) {
		s.end(token)
		return "", false
	}
	if hash, may := hashOf(si.who); !may || hash != si.hash {
		s.end(token)
		return "", false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if cur, ok := s.sessions[token]; ok {
		cur.until = now.Add(sessionLife)
		s.sessions[token] = cur
	}
	return si.who, true
}

func (s *signIns) end(token string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.sessions, token)
}

// passwordOK compares a name and password with the admin's, in time that
// does not say which was wrong.
func passwordOK(a Admin, name, password string) bool {
	nameOK := subtle.ConstantTimeCompare([]byte(name), []byte(a.Name)) == 1
	passOK := bcrypt.CompareHashAndPassword([]byte(a.Hash), []byte(password)) == nil
	return nameOK && passOK
}

// clientAddr is the address a request came from, without its port.
func clientAddr(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
