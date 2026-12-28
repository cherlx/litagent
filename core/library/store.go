package library

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

const (
	settingsFile = "settings.json"
	indexFile    = "index.json"
)

type rootMarker struct {
	Version int `json:"version"`
}

// Store owns the app-side library state in %LOCALAPPDATA%\litagent\library:
// settings and the rebuildable index cache. Book files live in the library root.
type Store struct {
	dir string
	mu  sync.Mutex
}

// DefaultDir returns %LOCALAPPDATA%\litagent\library, overridable via
// LITAGENT_DATA (used by tests and portable setups).
func DefaultDir() string {
	if d := strings.TrimSpace(os.Getenv("LITAGENT_DATA")); d != "" {
		return filepath.Clean(d)
	}
	base := strings.TrimSpace(os.Getenv("LOCALAPPDATA"))
	if base == "" {
		if c, err := os.UserCacheDir(); err == nil {
			base = c
		}
	}
	if base == "" {
		base = os.TempDir()
	}
	return filepath.Join(base, "litagent", "library")
}

func NewStore(dir string) *Store {
	if strings.TrimSpace(dir) == "" {
		dir = DefaultDir()
	}
	return &Store{dir: filepath.Clean(dir)}
}

func (s *Store) Dir() string       { return s.dir }
func (s *Store) CoversDir() string { return filepath.Join(s.dir, "covers") }
func (s *Store) CoverFilePath(key string) string {
	return filepath.Join(s.CoversDir(), key+".jpg")
}

func defaultSettings() Settings {
	return Settings{
		Version: SchemaVersion,
		View:    "grid",
		Sort:    "title",
	}
}

func normalizeSettings(st Settings) Settings {
	st.Version = SchemaVersion
	st.LibraryPath = strings.TrimSpace(st.LibraryPath)
	if st.LibraryPath != "" {
		if abs, err := filepath.Abs(st.LibraryPath); err == nil {
			st.LibraryPath = filepath.Clean(abs)
		}
	}
	if st.View != "list" {
		st.View = "grid"
	}
	switch st.Sort {
	case "title", "author", "series", "mtime", "added", "size":
	default:
		st.Sort = "title"
	}
	return st
}

func (s *Store) LoadSettings() (Settings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	raw, err := os.ReadFile(filepath.Join(s.dir, settingsFile))
	if err != nil {
		if os.IsNotExist(err) {
			return defaultSettings(), nil
		}
		return Settings{}, err
	}
	st := defaultSettings()
	if err := json.Unmarshal(raw, &st); err != nil {
		return Settings{}, err
	}
	return normalizeSettings(st), nil
}

func (s *Store) SaveSettings(st Settings) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	st = normalizeSettings(st)
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return err
	}
	return writeJSONAtomic(filepath.Join(s.dir, settingsFile), st)
}

// LoadEntries returns the cached index entries only when they belong to root.
func (s *Store) LoadEntries(root string) ([]Entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	raw, err := os.ReadFile(filepath.Join(s.dir, indexFile))
	if err != nil {
		if os.IsNotExist(err) {
			return []Entry{}, nil
		}
		return nil, err
	}
	var idx Index
	if err := json.Unmarshal(raw, &idx); err != nil {
		return []Entry{}, nil
	}
	if idx.Version != CacheVersion || !strings.EqualFold(filepath.Clean(idx.Root), filepath.Clean(root)) {
		return []Entry{}, nil
	}
	if idx.Entries == nil {
		idx.Entries = []Entry{}
	}
	return idx.Entries, nil
}

func (s *Store) SaveEntries(root string, entries []Entry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return err
	}
	if entries == nil {
		entries = []Entry{}
	}
	return writeJSONAtomic(filepath.Join(s.dir, indexFile), Index{
		Version: CacheVersion,
		Root:    filepath.Clean(root),
		Entries: entries,
	})
}

// EnsureRoot creates the library directory and its marker file if missing.
func (s *Store) EnsureRoot(root string) error {
	if strings.TrimSpace(root) == "" {
		return errors.New("не задана папка библиотеки")
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return err
	}
	marker := filepath.Join(root, RootMarkerFile)
	if _, err := os.Stat(marker); err == nil {
		return nil
	} else if !os.IsNotExist(err) {
		return err
	}
	return writeJSONAtomic(marker, rootMarker{Version: SchemaVersion})
}

// IsLibraryRoot reports whether the folder carries a litagent root marker.
func IsLibraryRoot(root string) bool {
	fi, err := os.Stat(filepath.Join(root, RootMarkerFile))
	return err == nil && !fi.IsDir()
}

// DirIsEmpty reports whether the folder has no entries.
func DirIsEmpty(root string) bool {
	f, err := os.Open(root)
	if err != nil {
		return false
	}
	defer f.Close()
	names, err := f.Readdirnames(1)
	return err != nil || len(names) == 0
}

func writeJSONAtomic(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() {
		tmp.Close()
		os.Remove(tmpName)
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		os.Remove(tmpName)
		return err
	}
	return nil
}
