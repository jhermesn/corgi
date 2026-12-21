package main

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/renameio/v2"
)

const randomSlugLength = 6

var (
	errSlugTaken     = errors.New("that ending is already in use")
	errInvalidSlug   = errors.New("use 1 to 50 letters, digits or hyphens in the ending")
	errInvalidTarget = errors.New("the destination must start with http:// or https://")

	slugPattern = regexp.MustCompile(`^[a-z0-9-]{1,50}$`)
)

type link struct {
	Slug    string    `json:"-"`
	Target  string    `json:"target"`
	Created time.Time `json:"created"`
	Expires time.Time `json:"expires,omitzero"`
}

func (l link) isExpired() bool { return !l.Expires.IsZero() && time.Now().After(l.Expires) }

// store reads from memory. Every change replaces the whole file atomically, so a
// copy of the file taken at any moment is a valid backup.
type store struct {
	path  string
	mu    sync.RWMutex
	links map[string]link
}

func openStore(path string) (*store, error) {
	s := &store{path: path, links: map[string]link{}}
	data, err := os.ReadFile(path) // #nosec G304 G703 -- the operator sets this path
	if errors.Is(err, fs.ErrNotExist) {
		return s, s.update(func(map[string]link) {})
	}
	if err != nil {
		return nil, err
	}
	return s, json.Unmarshal(data, &s.links)
}

func (s *store) get(slug string) (link, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	l, found := s.links[strings.ToLower(slug)]
	return l, found && !l.isExpired()
}

func (s *store) list() []link {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var active []link
	for slug, l := range s.links {
		if l.Slug = slug; !l.isExpired() {
			active = append(active, l)
		}
	}
	slices.SortFunc(active, func(a, b link) int { return b.Created.Compare(a.Created) })
	return active
}

func (s *store) add(slug, target string, lifetime time.Duration) error {
	if slug = strings.ToLower(slug); slug == "" {
		slug = strings.ToLower(rand.Text()[:randomSlugLength])
	}
	if !slugPattern.MatchString(slug) {
		return errInvalidSlug
	}
	if u, err := url.Parse(target); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return errInvalidTarget
	}
	l := link{Target: target, Created: time.Now().UTC()}
	if lifetime > 0 {
		l.Expires = l.Created.Add(lifetime)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if current, found := s.links[slug]; found && !current.isExpired() {
		return errSlugTaken
	}
	return s.update(func(links map[string]link) { links[slug] = l })
}

func (s *store) remove(slug string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.update(func(links map[string]link) { delete(links, slug) })
}

// update saves a changed copy first, so memory never holds what the disk does not.
func (s *store) update(change func(map[string]link)) error {
	links := maps.Clone(s.links)
	maps.DeleteFunc(links, func(_ string, l link) bool { return l.isExpired() })
	change(links)
	data, err := json.MarshalIndent(links, "", "  ")
	if err != nil {
		return err
	}
	if err := renameio.WriteFile(s.path, data, 0o600, renameio.WithTempDir(filepath.Dir(s.path))); err != nil {
		return err
	}
	s.links = links
	return nil
}
