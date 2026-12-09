package agent

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"

	"github.com/alexbruno/go-beyond-your-stack-starter/internal/domain"
)

// fingerprintInput is the canonical, stable representation of the inputs that
// feed a personalized AI plan. It is used to compute the input fingerprint so
// the UI can detect when a plan has become outdated.
type fingerprintInput struct {
	Skills []fingerprintSkill `json:"skills"`
	Goal   *fingerprintGoal   `json:"goal"`
	Path   []fingerprintStep  `json:"path"`
}

type fingerprintSkill struct {
	ID    int                `json:"id"`
	Level domain.Proficiency `json:"level"`
	Years int                `json:"years"`
	Note  string             `json:"note"`
}

type fingerprintGoal struct {
	Type         GoalTypeJSON `json:"type"`
	Description  string       `json:"description"`
	TargetSkills []int        `json:"targetSkills"`
}

type fingerprintStep struct {
	ID        int               `json:"id"`
	Completed bool              `json:"completed"`
	Note      string            `json:"note"`
	Notes     []domain.StepNote `json:"notes"`
}

// GoalTypeJSON is GoalType as a string for JSON stability.
type GoalTypeJSON string

// Fingerprint returns the SHA-256 hex digest of the canonical profile/goal/path
// input. Stable for unchanged inputs; changes when skills, goal, or path steps
// change.
func Fingerprint(profile domain.Profile, path domain.PathView) string {
	in := fingerprintInput{}

	skills := make([]fingerprintSkill, 0, len(profile.Skills))
	for _, sk := range profile.Skills {
		skills = append(skills, fingerprintSkill{
			ID:    sk.SkillID,
			Level: sk.Level,
			Years: sk.Years,
			Note:  sk.Note,
		})
	}
	sort.Slice(skills, func(i, j int) bool { return skills[i].ID < skills[j].ID })
	in.Skills = skills

	if profile.Goal != nil {
		targets := append([]int{}, profile.Goal.TargetSkills...)
		sort.Ints(targets)
		in.Goal = &fingerprintGoal{
			Type:         GoalTypeJSON(profile.Goal.Type),
			Description:  profile.Goal.Description,
			TargetSkills: targets,
		}
	}

	steps := make([]fingerprintStep, 0, len(path.Steps))
	for _, st := range path.Steps {
		steps = append(steps, fingerprintStep{
			ID:        st.Skill.ID,
			Completed: st.Completed,
			Note:      st.Note,
			Notes:     st.Notes,
		})
	}
	in.Path = steps

	data, err := json.Marshal(in)
	if err != nil {
		// Should not happen; return a deterministic empty fingerprint.
		return ""
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
