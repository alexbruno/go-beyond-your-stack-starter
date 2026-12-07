package agent

import (
	"fmt"
	"sort"
	"strings"

	"github.com/alexbruno/go-beyond-your-stack-starter/internal/domain"
)

// Fallback reasons (SPEC §11), secret-free exact strings.
const (
	ReasonNoConfig        = "No AI provider configured"
	ReasonSimulated       = "Simulated failure — showing deterministic guidance"
	ReasonTimeout         = "AI request timed out — showing deterministic guidance"
	ReasonAuth            = "AI authentication failed — check the provider configuration"
	ReasonRequestFailed   = "AI request failed — showing deterministic guidance"
	ReasonInvalidOutput   = "Invalid AI output — showing deterministic guidance"
	ReasonNoPath          = "No active learning path — set a goal to generate a plan"
	ReasonNoTaxonomyMatch = "No taxonomy skill matched the goal description"
)

// FallbackPlan returns deterministic plan guidance when no AI result is
// available. With an active path it covers every active step in path order;
// without a goal/path it returns a set-a-goal message with empty steps.
func FallbackPlan(profile domain.Profile, path domain.PathView) PlanResult {
	reason := ReasonNoConfig
	result := PlanResult{
		Mode:           "fallback",
		FallbackReason: reason,
		Steps:          []PlanStep{},
	}

	desc := ""
	if profile.Goal != nil {
		desc = profile.Goal.Description
	}

	if profile.Goal == nil || path.State == domain.StateNoGoal || len(path.Steps) == 0 {
		result.Summary = "No active learning path. Set a goal (role, project, or new stack) with target skills to generate a personalized plan."
		result.MiniProject = ""
		result.MasteryCheck = ""
		result.NextStepGuidance = "Set a goal first, then generate a plan."
		return result
	}

	nextID := path.NextStepID
	nextPath := nextStepPathLabel(path, nextID)

	result.Summary = fmt.Sprintf("Goal: %s. %d active steps, %d completed; start with %s.", desc, path.TotalCount, path.CompletedCount, nextPath)

	// Precompute skill lookup for the path steps.
	stepByID := make(map[int]domain.PathStep, len(path.Steps))
	for _, st := range path.Steps {
		stepByID[st.Skill.ID] = st
	}
	// Active skill IDs set.
	activeIDs := make(map[int]struct{}, len(path.Steps))
	for _, st := range path.Steps {
		activeIDs[st.Skill.ID] = struct{}{}
	}

	steps := make([]PlanStep, 0, len(path.Steps))
	for _, st := range path.Steps {
		ps := PlanStep{
			Skill:        st.Skill,
			Path:         st.Path,
			StudyFocus:   fallbackStudyFocus(st, stepByID, activeIDs),
			Exercise:     fallbackExercise(st, stepByID, activeIDs),
			MasteryCheck: fallbackMasteryCheck(st.Skill.Name),
		}
		steps = append(steps, ps)
	}
	result.Steps = steps

	// Target skill names are the target-role steps (or all steps if none).
	targetNames := []string{}
	for _, st := range path.Steps {
		if st.Role == domain.RoleTarget {
			targetNames = append(targetNames, st.Skill.Name)
		}
	}
	if len(targetNames) == 0 {
		for _, st := range path.Steps {
			targetNames = append(targetNames, st.Skill.Name)
		}
	}

	result.MiniProject = fmt.Sprintf("Build a small project that uses %s and demonstrates %s.", strings.Join(targetNames, ", "), nextPath)
	result.MasteryCheck = fmt.Sprintf("Can you explain and apply %s without notes?", strings.Join(targetNames, ", "))
	result.NextStepGuidance = fmt.Sprintf("Start with %s; it unlocks the remaining steps in the path.", nextPath)
	return result
}

func nextStepPathLabel(path domain.PathView, nextID *int) string {
	if nextID == nil {
		return "the first step"
	}
	for _, st := range path.Steps {
		if st.Skill.ID == *nextID {
			if len(st.Path) > 0 {
				return strings.Join(st.Path, " › ")
			}
			return st.Skill.Name
		}
	}
	return "the next step"
}

func fallbackStudyFocus(st domain.PathStep, stepByID map[int]domain.PathStep, activeIDs map[int]struct{}) string {
	skill := st.Skill
	// Determine if foundation: pending or context prerequisite exists, or an
	// owned prerequisite is at Beginner.
	foundation := len(st.PendingPrerequisites) > 0 || len(st.ContextPrerequisites) > 0
	if !foundation {
		for _, op := range st.OwnedPrerequisites {
			if op.Level == domain.Beginner {
				foundation = true
				break
			}
		}
	}
	if foundation {
		// Reinforce pending/context or Beginner-owned ancestors before applying.
		ancestors := []string{}
		for _, p := range st.PendingPrerequisites {
			ancestors = append(ancestors, p.Name)
		}
		for _, p := range st.ContextPrerequisites {
			ancestors = append(ancestors, p.Name)
		}
		for _, op := range st.OwnedPrerequisites {
			if op.Level == domain.Beginner {
				ancestors = append(ancestors, op.Skill.Name)
			}
		}
		if len(ancestors) == 0 {
			ancestors = append(ancestors, "the prerequisites")
		}
		return fmt.Sprintf("Reinforce %s before applying %s.", strings.Join(ancestors, ", "), skill.Name)
	}
	return fmt.Sprintf("Apply %s in a focused exercise.", skill.Name)
}

func fallbackExercise(st domain.PathStep, stepByID map[int]domain.PathStep, activeIDs map[int]struct{}) string {
	skill := st.Skill
	prereqs := []string{}
	for _, p := range st.OwnedPrerequisites {
		prereqs = append(prereqs, p.Skill.Name)
	}
	for _, p := range st.ContextPrerequisites {
		prereqs = append(prereqs, p.Name)
	}
	using := "the available prerequisites"
	if len(prereqs) > 0 {
		using = strings.Join(prereqs, ", ")
	}
	return fmt.Sprintf("Build a small %s exercise using %s.", skill.Name, using)
}

func fallbackMasteryCheck(skillName string) string {
	return fmt.Sprintf("Explain %s, complete one exercise, and apply it in the mini-project.", skillName)
}

// FallbackSuggestions returns deterministic goal-to-skill suggestions using a
// token matcher over the taxonomy.
func FallbackSuggestions(tax *domain.Taxonomy, profile domain.Profile, goalType string, description string) SuggestionsResult {
	result := SuggestionsResult{
		Mode:        "fallback",
		Suggestions: []Suggestion{},
	}

	tokens := tokenize(description)
	if len(tokens) == 0 {
		result.FallbackReason = ReasonNoTaxonomyMatch
		return result
	}

	type scored struct {
		skill  *domain.Skill
		score  int
		reason string
	}
	scoredList := []scored{}
	owned := profileSkills(profile)

	for _, sk := range tax.Skills() {
		if _, ok := owned[sk.ID]; ok {
			continue // don't suggest skills the user already owns
		}
		// Sum scores across all tokens so multi-token names (e.g. "Next.js")
		// rank above single-token matches. Keep the reason from the
		// highest-scoring single token.
		totalScore := 0
		bestReason := ""
		bestTokenScore := 0
		for _, tok := range tokens {
			score, reason := scoreSkill(tax, sk, tok)
			totalScore += score
			if score > bestTokenScore {
				bestTokenScore = score
				bestReason = reason
			}
		}
		if totalScore > 0 {
			scoredList = append(scoredList, scored{skill: sk, score: totalScore, reason: bestReason})
		}
	}

	// Sort: score desc, then depth asc, name asc, ID asc.
	sort.Slice(scoredList, func(i, j int) bool {
		a, b := scoredList[i], scoredList[j]
		if a.score != b.score {
			return a.score > b.score
		}
		da, _ := tax.Depth(a.skill.ID)
		db, _ := tax.Depth(b.skill.ID)
		if da != db {
			return da < db
		}
		if a.skill.Name != b.skill.Name {
			return a.skill.Name < b.skill.Name
		}
		return a.skill.ID < b.skill.ID
	})

	suggestions := []Suggestion{}
	limit := 5
	if len(scoredList) < limit {
		limit = len(scoredList)
	}
	for i := 0; i < limit; i++ {
		s := scoredList[i]
		suggestions = append(suggestions, Suggestion{
			Skill:     *s.skill,
			Path:      skillPath(tax, s.skill.ID),
			Rationale: s.reason,
		})
	}
	result.Suggestions = suggestions
	if len(suggestions) == 0 {
		result.FallbackReason = ReasonNoTaxonomyMatch
	}
	return result
}

func tokenize(description string) []string {
	lower := strings.ToLower(description)
	var tokens []string
	var cur strings.Builder
	for _, r := range lower {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			cur.WriteRune(r)
		} else {
			if cur.Len() >= 2 {
				tokens = append(tokens, cur.String())
			}
			cur.Reset()
		}
	}
	if cur.Len() >= 2 {
		tokens = append(tokens, cur.String())
	}
	// Deduplicate tokens preserving order.
	seen := make(map[string]struct{})
	out := []string{}
	for _, t := range tokens {
		if _, ok := seen[t]; ok {
			continue
		}
		seen[t] = struct{}{}
		out = append(out, t)
	}
	return out
}

func scoreSkill(tax *domain.Taxonomy, sk *domain.Skill, token string) (int, string) {
	nameLower := strings.ToLower(sk.Name)
	if nameLower == token {
		return 3, fmt.Sprintf("Matches '%s' in the goal description", token)
	}
	if strings.Contains(nameLower, token) {
		return 2, fmt.Sprintf("Matches '%s' in the goal description", token)
	}
	// Ancestor name/path contains token.
	ancestors, _ := tax.Ancestors(sk.ID)
	pathNames, _ := tax.Path(sk.ID)
	for _, a := range ancestors {
		if strings.Contains(strings.ToLower(a.Name), token) {
			return 1, fmt.Sprintf("Related to %s", a.Name)
		}
	}
	for _, pn := range pathNames {
		if strings.Contains(strings.ToLower(pn), token) {
			return 1, fmt.Sprintf("Related to %s", pn)
		}
	}
	return 0, ""
}

func profileSkills(profile domain.Profile) map[int]struct{} {
	out := make(map[int]struct{}, len(profile.Skills))
	for _, sk := range profile.Skills {
		out[sk.SkillID] = struct{}{}
	}
	return out
}

func skillPath(tax *domain.Taxonomy, id int) []string {
	p, _ := tax.Path(id)
	if p == nil {
		return []string{}
	}
	return p
}

// FallbackReplan returns deterministic replanning commentary.
func FallbackReplan(profile domain.Profile, path domain.PathView, adaptation *AdaptationSummary) ReplanResult {
	result := ReplanResult{
		Mode:           "fallback",
		FallbackReason: ReasonNoConfig,
	}

	if profile.Goal == nil || path.State == domain.StateNoGoal || len(path.Steps) == 0 {
		result.Summary = "No active learning path. Set a goal to enable adaptive replanning."
		result.Impact = "No path change detected."
		result.NextFocus = "Set a goal first, then generate a plan."
		return result
	}

	result.Summary = fmt.Sprintf("Path has %d active steps; %d completed (%d%%).", path.TotalCount, path.CompletedCount, path.Percent)

	if adaptation != nil {
		result.Impact = fmt.Sprintf("%d added, %d removed, %d completed kept, %d archived (progress preserved).",
			adaptation.Added, adaptation.Removed, adaptation.KeptCompleted, adaptation.ArchivedCompleted)
	} else {
		result.Impact = "No path change detected."
	}

	nextID := path.NextStepID
	if nextID == nil {
		result.NextFocus = "All steps complete; update or expand the goal."
	} else {
		result.NextFocus = fmt.Sprintf("Continue with %s.", nextStepPathLabel(path, nextID))
	}
	return result
}
