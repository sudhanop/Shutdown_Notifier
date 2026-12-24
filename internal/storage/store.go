package storage

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// Store is a generic JSON-file store with atomic writes and an in-memory mutex.
type Store struct {
	dir string
	mu  sync.Mutex
}

func New(dir string) *Store {
	_ = os.MkdirAll(dir, 0755)
	return &Store{dir: dir}
}

// path returns the full path for a file name.
func (s *Store) path(name string) string {
	return filepath.Join(s.dir, name)
}

// readJSON reads and unmarshals a JSON file into v. Returns errNotExist if missing.
func (s *Store) readJSON(name string, v interface{}) error {
	data, err := os.ReadFile(s.path(name))
	if err != nil {
		return err
	}
	return json.Unmarshal(data, v)
}

// writeJSON atomically writes v as JSON to name.
func (s *Store) writeJSON(name string, v interface{}) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')

	tmp := s.path(name) + ".tmp"
	if err := os.WriteFile(tmp, data, 0644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path(name))
}

// Exists returns true if the file exists.
func (s *Store) Exists(name string) bool {
	_, err := os.Stat(s.path(name))
	return err == nil
}

// ErrNotExist is returned when a store file is missing.
var ErrNotExist = fmt.Errorf("store: file does not exist")

// IsNotExist checks if an error is a missing-file error.
func IsNotExist(err error) bool {
	return os.IsNotExist(err)
}
