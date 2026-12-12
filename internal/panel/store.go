// SPDX-License-Identifier: AGPL-3.0-or-later

package panel

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"time"
)

// Server is a Novra server the panel manages.
type Server struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Host is where its management API is: host and port.
	Host string `json:"host"`
	// Token is the bearer token its API asks for.
	Token string `json:"token"`
	// Pin is the SHA-256 of its certificate's public key, in hex.
	Pin   string    `json:"pin"`
	Added time.Time `json:"added"`
}

// ErrNoServer is a server the panel does not have.
var ErrNoServer = errors.New("no such server")

// ErrSameServer is a server the panel has already.
var ErrSameServer = errors.New("this server is in the panel already")

// maxName is how long a server's name may be.
const maxName = 64

// Store keeps the servers in a file, read again when it changes: a
// command adds servers beside a running panel.
type Store struct {
	path string
	mu   sync.Mutex
	at   time.Time
	size int64
	list []Server
}

type storeFile struct {
	Servers []Server `json:"servers"`
}

// OpenStore opens the file of servers at path; a file that is not there
// is a panel with none.
func OpenStore(path string) (*Store, error) {
	s := &Store{path: path}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.loadLocked(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) loadLocked() error {
	fi, err := os.Stat(s.path)
	if errors.Is(err, os.ErrNotExist) {
		s.list, s.at, s.size = nil, time.Time{}, 0
		return nil
	}
	if err != nil {
		return err
	}
	if s.list != nil && fi.ModTime().Equal(s.at) && fi.Size() == s.size {
		return nil
	}
	b, err := os.ReadFile(s.path)
	if err != nil {
		return err
	}
	var f storeFile
	if err := json.Unmarshal(b, &f); err != nil {
		return fmt.Errorf("%s: %w", s.path, err)
	}
	if f.Servers == nil {
		f.Servers = []Server{}
	}
	s.list, s.at, s.size = f.Servers, fi.ModTime(), fi.Size()
	return nil
}

func (s *Store) saveLocked() error {
	b, err := json.MarshalIndent(storeFile{Servers: s.list}, "", "  ")
	if err != nil {
		return err
	}
	if err := writeAtomic(s.path, append(b, '\n')); err != nil {
		return err
	}
	if fi, err := os.Stat(s.path); err == nil {
		s.at, s.size = fi.ModTime(), fi.Size()
	}
	return nil
}

// List is every server, in the order they were added.
func (s *Store) List() ([]Server, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.loadLocked(); err != nil {
		return nil, err
	}
	return slices.Clone(s.list), nil
}

// Get is one server.
func (s *Store) Get(id string) (Server, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.loadLocked(); err != nil {
		return Server{}, err
	}
	for _, sv := range s.list {
		if sv.ID == id {
			return sv, nil
		}
	}
	return Server{}, ErrNoServer
}

// Add keeps a new server, giving it an ID; a server with the same address
// and key is the same server.
func (s *Store) Add(sv Server) (Server, error) {
	name, err := cleanName(sv.Name)
	if err != nil {
		return Server{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.loadLocked(); err != nil {
		return Server{}, err
	}
	for _, o := range s.list {
		if o.Host == sv.Host && o.Pin == sv.Pin {
			return Server{}, ErrSameServer
		}
	}
	b := make([]byte, 6)
	rand.Read(b)
	sv.ID, sv.Name, sv.Added = hex.EncodeToString(b), name, time.Now().UTC().Truncate(time.Second)
	s.list = append(s.list, sv)
	if err := s.saveLocked(); err != nil {
		s.list = s.list[:len(s.list)-1]
		return Server{}, err
	}
	return sv, nil
}

// Rename gives a server another name.
func (s *Store) Rename(id, name string) (Server, error) {
	name, err := cleanName(name)
	if err != nil {
		return Server{}, err
	}
	return s.change(id, func(sv *Server) { sv.Name = name })
}

// Update gives a server a new address, token and pin, as the server's own
// line now says: after its API was moved or its token changed.
func (s *Store) Update(id string, host, token, pin string) (Server, error) {
	return s.change(id, func(sv *Server) { sv.Host, sv.Token, sv.Pin = host, token, pin })
}

func (s *Store) change(id string, fn func(*Server)) (Server, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.loadLocked(); err != nil {
		return Server{}, err
	}
	for i := range s.list {
		if s.list[i].ID == id {
			was := s.list[i]
			fn(&s.list[i])
			if err := s.saveLocked(); err != nil {
				s.list[i] = was
				return Server{}, err
			}
			return s.list[i], nil
		}
	}
	return Server{}, ErrNoServer
}

// Remove forgets a server; the server itself is not touched.
func (s *Store) Remove(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.loadLocked(); err != nil {
		return err
	}
	i := slices.IndexFunc(s.list, func(sv Server) bool { return sv.ID == id })
	if i < 0 {
		return ErrNoServer
	}
	was := slices.Clone(s.list)
	s.list = slices.Delete(s.list, i, i+1)
	if err := s.saveLocked(); err != nil {
		s.list = was
		return err
	}
	return nil
}

// badName is a name the panel will not keep.
type badName struct{ why string }

func (e badName) Error() string { return e.why }

func cleanName(name string) (string, error) {
	name = strings.Join(strings.Fields(name), " ")
	if name == "" {
		return "", badName{"a server needs a name"}
	}
	if len([]rune(name)) > maxName {
		return "", badName{fmt.Sprintf("a server's name may be %d letters long at most", maxName)}
	}
	for _, r := range name {
		if r < ' ' || r == 0x7f {
			return "", badName{"a server's name may not hold control characters"}
		}
	}
	return name, nil
}

// Replace puts list in the place of every server, as a backup has them.
func (s *Store) Replace(list []Server) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if list == nil {
		list = []Server{}
	}
	s.list = slices.Clone(list)
	return s.saveLocked()
}
