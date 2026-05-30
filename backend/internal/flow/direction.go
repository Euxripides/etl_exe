package flow

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

type DirectionStore struct {
	mu      sync.RWMutex
	Aliases map[string]string `json:"aliases"`
	path    string
}

func NewDirectionStore(path string) *DirectionStore {
	s := &DirectionStore{
		Aliases: make(map[string]string),
		path:    path,
	}
	s.load()
	return s
}

func (s *DirectionStore) load() {
	data, err := os.ReadFile(s.path)
	if err != nil {
		return
	}
	var aliases map[string]string
	if json.Unmarshal(data, &aliases) == nil {
		s.mu.Lock()
		s.Aliases = aliases
		s.mu.Unlock()
	}
}

func (s *DirectionStore) Save() error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	data, err := json.MarshalIndent(s.Aliases, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(s.path)
	os.MkdirAll(dir, 0755)

	tmpPath := s.path + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0644); err != nil {
		return err
	}
	return os.Rename(tmpPath, s.path)
}

func (s *DirectionStore) SetAliases(aliases map[string]string) error {
	s.mu.Lock()
	s.Aliases = aliases
	s.mu.Unlock()
	return s.Save()
}

func (s *DirectionStore) Normalize(value string) string {
	if value == "" {
		return ""
	}
	trimmed := strings.TrimSpace(value)
	s.mu.RLock()
	if mapped, ok := s.Aliases[trimmed]; ok {
		s.mu.RUnlock()
		return mapped
	}
	s.mu.RUnlock()

	result := NormalizeDirection(value)
	if result == value {
		s.mu.RLock()
		if mapped, ok := s.Aliases[result]; ok {
			s.mu.RUnlock()
			return mapped
		}
		s.mu.RUnlock()
	}
	return result
}
