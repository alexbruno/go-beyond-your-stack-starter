package domain

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
)

// Skill is a node in the skill taxonomy.
type Skill struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	ParentID *int   `json:"parentId"` // null for roots
}

// taxonomySkill is the wire format of skills.json, which uses snake_case.
type taxonomySkill struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	ParentID *int   `json:"parent_id"` // null for roots
}

// Proficiency is a skill proficiency level.
type Proficiency string

const (
	Beginner     Proficiency = "Beginner"
	Intermediate Proficiency = "Intermediate"
	Advanced     Proficiency = "Advanced"
)

// GoalType is the kind of goal a user can set.
type GoalType string

const (
	RoleType     GoalType = "role"
	ProjectType  GoalType = "project"
	NewStackType GoalType = "new_stack"
)

// ProfileSkill is a skill the user currently possesses.
type ProfileSkill struct {
	SkillID int         `json:"skillId"`
	Level   Proficiency `json:"level"`
	Years   int         `json:"years"` // >= 0
	Note    string      `json:"note"`  // optional, <= 280 runes
}

// Goal is a user-defined learning goal with explicit target skills.
type Goal struct {
	Type         GoalType `json:"type"`
	Description  string   `json:"description"`  // non-blank, <= 200 runes
	TargetSkills []int    `json:"targetSkills"` // >= 1, unique, known
}

// GapOverrides are manual intent sets for gap refinement.
type GapOverrides struct {
	Added   []int `json:"added"`
	Removed []int `json:"removed"`
}

// StepNote is a single timestamped study note entry for a learning path step.
type StepNote struct {
	Text      string `json:"text"`
	CreatedAt string `json:"createdAt"`
}

// StepProgress is the persisted completion state and optional note for one
// skill step. It is keyed by skill ID in Profile.Progress.
type StepProgress struct {
	Completed bool       `json:"completed"`
	Note      string     `json:"note"` // trimmed, <= 280 runes
	Notes     []StepNote `json:"notes,omitempty"`
}

// Profile is the user's skill profile.
type Profile struct {
	Skills       []ProfileSkill       `json:"skills"`       // may be empty, never null in JSON
	Goal         *Goal                `json:"goal"`         // may be null
	GapOverrides GapOverrides         `json:"gapOverrides"` // always present, arrays never null
	Progress     map[int]StepProgress `json:"progress"`     // always {}, never null
}

// Taxonomy holds the skill graph with parent/child relationships.
type Taxonomy struct {
	byID   map[int]*Skill
	skills []*Skill
}

// LoadTaxonomy reads and validates a taxonomy JSON file.
func LoadTaxonomy(path string) (*Taxonomy, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read taxonomy %q: %w", path, err)
	}
	var raw []taxonomySkill
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("parse taxonomy %q: %w", path, err)
	}
	if len(raw) == 0 {
		return nil, fmt.Errorf("taxonomy %q is empty", path)
	}

	seen := make(map[int]struct{}, len(raw))
	nodes := make([]*Skill, 0, len(raw))
	byID := make(map[int]*Skill, len(raw))
	for i := range raw {
		src := &raw[i]
		s := &Skill{ID: src.ID, Name: src.Name, ParentID: src.ParentID}
		if _, ok := seen[s.ID]; ok {
			return nil, fmt.Errorf("taxonomy %q: duplicate skill id %d", path, s.ID)
		}
		seen[s.ID] = struct{}{}
		nodes = append(nodes, s)
		byID[s.ID] = s
	}

	// Validate every parentId resolves and the graph is acyclic.
	for _, s := range nodes {
		if s.ParentID == nil {
			continue
		}
		if _, ok := byID[*s.ParentID]; !ok {
			return nil, fmt.Errorf("taxonomy %q: skill %d (%q) references unknown parent %d", path, s.ID, s.Name, *s.ParentID)
		}
		if hasCycle(byID, s.ID) {
			return nil, fmt.Errorf("taxonomy %q: cycle detected at skill %d (%q)", path, s.ID, s.Name)
		}
	}

	sort.Slice(nodes, func(i, j int) bool {
		if strings.ToLower(nodes[i].Name) != strings.ToLower(nodes[j].Name) {
			return strings.ToLower(nodes[i].Name) < strings.ToLower(nodes[j].Name)
		}
		return nodes[i].ID < nodes[j].ID
	})

	return &Taxonomy{byID: byID, skills: nodes}, nil
}

func hasCycle(byID map[int]*Skill, start int) bool {
	visited := make(map[int]struct{})
	cur := start
	for {
		s := byID[cur]
		if s == nil || s.ParentID == nil {
			return false
		}
		next := *s.ParentID
		if next == start {
			return true
		}
		if _, ok := visited[next]; ok {
			return true
		}
		visited[cur] = struct{}{}
		cur = next
	}
}

// Skills returns all skills sorted by lowercase name then ID.
func (t *Taxonomy) Skills() []*Skill {
	out := make([]*Skill, len(t.skills))
	copy(out, t.skills)
	return out
}

// SkillByID returns the skill with the given id, or nil if not found.
func (t *Taxonomy) SkillByID(id int) *Skill {
	return t.byID[id]
}

// Depth returns the depth of a skill (root = 0).
func (t *Taxonomy) Depth(id int) (int, bool) {
	s := t.byID[id]
	if s == nil {
		return 0, false
	}
	d := 0
	visited := make(map[int]struct{})
	cur := id
	for {
		p := s.ParentID
		if p == nil {
			return d, true
		}
		if _, ok := visited[*p]; ok {
			return d, false // defensive cycle
		}
		visited[cur] = struct{}{}
		d++
		cur = *p
		s = t.byID[cur]
		if s == nil {
			return d, false
		}
	}
}

// Path returns the root-to-leaf names for a skill, e.g. ["SQL", "PostgreSQL"].
func (t *Taxonomy) Path(id int) ([]string, bool) {
	s := t.byID[id]
	if s == nil {
		return nil, false
	}
	var parts []string
	visited := make(map[int]struct{})
	cur := id
	for {
		parts = append([]string{s.Name}, parts...)
		if s.ParentID == nil {
			return parts, true
		}
		if _, ok := visited[*s.ParentID]; ok {
			return parts, false
		}
		visited[cur] = struct{}{}
		cur = *s.ParentID
		s = t.byID[cur]
		if s == nil {
			return parts, false
		}
	}
}

// Ancestors returns the skill's ancestors from root to direct parent
// (excluding the skill itself), cycle-safe. Returns ok=false if the skill is
// unknown.
func (t *Taxonomy) Ancestors(id int) ([]*Skill, bool) {
	s := t.byID[id]
	if s == nil {
		return nil, false
	}
	var ancestors []*Skill
	visited := make(map[int]struct{})
	cur := id
	for {
		p := s.ParentID
		if p == nil {
			break
		}
		if _, ok := visited[*p]; ok {
			break // defensive cycle
		}
		parent := t.byID[*p]
		if parent == nil {
			break
		}
		visited[cur] = struct{}{}
		ancestors = append([]*Skill{parent}, ancestors...)
		cur = *p
		s = parent
	}
	return ancestors, true
}
