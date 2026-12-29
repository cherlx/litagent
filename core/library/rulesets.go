package library

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const rulesetsFile = "rulesets.json"

// RuleSet is the per-book set of disabled rule IDs. Rules not listed here
// (including new rules added to the catalog later) are enabled by default.
type RuleSet struct {
	Disabled []string `json:"disabled"`
}

func (s *Store) loadRuleSetsLocked() (map[string]RuleSet, error) {
	raw, err := os.ReadFile(filepath.Join(s.dir, rulesetsFile))
	if err != nil {
		if os.IsNotExist(err) {
			return map[string]RuleSet{}, nil
		}
		return nil, err
	}
	m := map[string]RuleSet{}
	if err := json.Unmarshal(raw, &m); err != nil {
		// A broken cache-like file must not brick opening books.
		return map[string]RuleSet{}, nil
	}
	return m, nil
}

func normalizeDisabled(in []string) []string {
	seen := make(map[string]bool, len(in))
	out := make([]string, 0, len(in))
	for _, id := range in {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

// LoadRuleSet returns the saved disabled-rule set for the book key. The bool is
// false when nothing is saved (or the saved set is empty).
func (s *Store) LoadRuleSet(key string) (RuleSet, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, err := s.loadRuleSetsLocked()
	if err != nil {
		return RuleSet{}, false, err
	}
	rs, ok := m[key]
	if !ok {
		return RuleSet{}, false, nil
	}
	rs.Disabled = normalizeDisabled(rs.Disabled)
	if len(rs.Disabled) == 0 {
		return RuleSet{}, false, nil
	}
	return rs, true, nil
}

// SaveRuleSet stores the disabled-rule set for key. An empty set removes the
// entry (the book is back to the default "all profile rules enabled").
func (s *Store) SaveRuleSet(key string, disabled []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	key = strings.TrimSpace(key)
	if key == "" {
		return errors.New("пустой ключ книги")
	}
	m, err := s.loadRuleSetsLocked()
	if err != nil {
		return err
	}
	disabled = normalizeDisabled(disabled)
	if len(disabled) == 0 {
		delete(m, key)
	} else {
		m[key] = RuleSet{Disabled: disabled}
	}
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return err
	}
	return writeJSONAtomic(filepath.Join(s.dir, rulesetsFile), m)
}

// DeleteRuleSet forgets the saved set for key.
func (s *Store) DeleteRuleSet(key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, err := s.loadRuleSetsLocked()
	if err != nil {
		return err
	}
	if _, ok := m[key]; !ok {
		return nil
	}
	delete(m, key)
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return err
	}
	return writeJSONAtomic(filepath.Join(s.dir, rulesetsFile), m)
}
