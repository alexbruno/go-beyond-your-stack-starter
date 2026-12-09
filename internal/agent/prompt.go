package agent

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/alexbruno/go-beyond-your-stack-starter/internal/domain"
)

// systemInstruction is the strict system instruction for all AI flows.
const systemInstruction = "You are a learning-path coach. Return only one JSON object matching the requested schema; do not use markdown; use only taxonomy/path IDs provided; be concise."

// stripMarkdownFences removes optional ```json ... ``` fences from an AI
// response so the raw JSON can be parsed.
func stripMarkdownFences(text string) string {
	text = strings.TrimSpace(text)
	if strings.HasPrefix(text, "```") {
		// Drop the opening fence line.
		nl := strings.IndexByte(text, '\n')
		if nl == -1 {
			text = strings.TrimPrefix(text, "```")
		} else {
			text = text[nl+1:]
		}
		text = strings.TrimSpace(text)
		// Optionally drop a leading language tag like "json".
		if tag := strings.SplitN(text, " ", 2)[0]; strings.EqualFold(tag, "json") {
			text = strings.TrimSpace(text[len(tag):])
		}
		// Drop the closing fence.
		if idx := strings.LastIndex(text, "```"); idx != -1 {
			text = text[:idx]
		}
	}
	return strings.TrimSpace(text)
}

// planUserPrompt builds the user prompt for the personalized plan flow.
func planUserPrompt(profile domain.Profile, path domain.PathView) string {
	var b strings.Builder
	b.WriteString("TASK: personalized_learning_plan\n")
	b.WriteString("PROFILE:\n")
	b.WriteString(fmt.Sprintf("  skills: %d\n", len(profile.Skills)))
	for _, sk := range profile.Skills {
		b.WriteString(fmt.Sprintf("    - id=%d level=%s years=%d note=%q\n", sk.SkillID, sk.Level, sk.Years, sk.Note))
	}
	if profile.Goal != nil {
		b.WriteString(fmt.Sprintf("  goal: type=%s description=%q targets=%v\n", profile.Goal.Type, profile.Goal.Description, profile.Goal.TargetSkills))
	} else {
		b.WriteString("  goal: none\n")
	}
	b.WriteString("ACTIVE PATH:\n")
	b.WriteString(fmt.Sprintf("  state=%s steps=%d completed=%d/%d\n", path.State, path.TotalCount, path.CompletedCount, path.TotalCount))
	for _, st := range path.Steps {
		b.WriteString(fmt.Sprintf("    - id=%d name=%q path=%s role=%s completed=%v studyFocus=%s note=%q\n", st.Skill.ID, st.Skill.Name, strings.Join(st.Path, " › "), st.Role, st.Completed, st.StudyFocus, st.Note))
		appendRecentNotes(&b, st.Notes)
	}
	b.WriteString("SCHEMA:\n")
	b.WriteString(`{"summary":"","steps":[{"skillId":0,"studyFocus":"","exercise":"","masteryCheck":""}],"miniProject":"","masteryCheck":"","nextStepGuidance":""}`)
	return b.String()
}

// suggestUserPrompt builds the user prompt for goal-to-skill suggestions.
func suggestUserPrompt(goalType string, description string, profile domain.Profile, skills []*domain.Skill) string {
	var b strings.Builder
	b.WriteString("TASK: goal_to_skill_suggestions\n")
	b.WriteString(fmt.Sprintf("goalType=%s description=%q\n", goalType, description))
	b.WriteString("PROFILE:\n")
	b.WriteString(fmt.Sprintf("  skills: %d\n", len(profile.Skills)))
	for _, sk := range profile.Skills {
		b.WriteString(fmt.Sprintf("    - id=%d level=%s\n", sk.SkillID, sk.Level))
	}
	b.WriteString("TAXONOMY:\n")
	for _, sk := range skills {
		b.WriteString(fmt.Sprintf("    - id=%d name=%q\n", sk.ID, sk.Name))
	}
	b.WriteString("SCHEMA:\n")
	b.WriteString(`{"suggestions":[{"skillId":0,"rationale":""}]}`)
	return b.String()
}

// replanUserPrompt builds the user prompt for adaptive replanning.
func replanUserPrompt(profile domain.Profile, path domain.PathView, adaptation *AdaptationSummary) string {
	var b strings.Builder
	b.WriteString("TASK: adaptive_replanning\n")
	nextStepID := "none"
	if path.NextStepID != nil {
		nextStepID = strconv.Itoa(*path.NextStepID)
	}
	b.WriteString(fmt.Sprintf("state=%s steps=%d completed=%d/%d nextStepId=%s\n", path.State, path.TotalCount, path.CompletedCount, path.TotalCount, nextStepID))
	if profile.Goal != nil {
		b.WriteString(fmt.Sprintf("goal: type=%s description=%q\n", profile.Goal.Type, profile.Goal.Description))
	}
	b.WriteString("ACTIVE PATH STEPS:\n")
	if len(path.Steps) == 0 {
		b.WriteString("  (none)\n")
	}
	for _, st := range path.Steps {
		b.WriteString(fmt.Sprintf("  - id=%d name=%q path=%s role=%s completed=%v note=%q\n", st.Skill.ID, st.Skill.Name, strings.Join(st.Path, " › "), st.Role, st.Completed, st.Note))
		appendRecentNotes(&b, st.Notes)
	}
	if adaptation != nil {
		b.WriteString(fmt.Sprintf("adaptation: added=%d removed=%d keptCompleted=%d archivedCompleted=%d\n", adaptation.Added, adaptation.Removed, adaptation.KeptCompleted, adaptation.ArchivedCompleted))
	} else {
		b.WriteString("adaptation: none\n")
	}
	b.WriteString("SCHEMA:\n")
	b.WriteString(`{"summary":"","impact":"","nextFocus":""}`)
	return b.String()
}

// appendRecentNotes renders up to the 3 most recent timeline notes for a step,
// each truncated to 120 runes, in a bounded recentNotes=[...] fragment.
// Notes are stored newest-first, so the leading entries are the most recent.
func appendRecentNotes(b *strings.Builder, notes []domain.StepNote) {
	if len(notes) == 0 {
		return
	}
	recent := notes
	if len(recent) > 3 {
		recent = recent[:3]
	}
	parts := make([]string, 0, len(recent))
	for _, n := range recent {
		text := n.Text
		if runes := utf8.RuneCountInString(text); runes > 120 {
			text = string([]rune(text)[:120])
		}
		day := n.CreatedAt
		if idx := strings.IndexByte(day, 'T'); idx >= 0 {
			day = day[:idx]
		}
		parts = append(parts, fmt.Sprintf("%s: %s", day, text))
	}
	b.WriteString(fmt.Sprintf("      recentNotes=[%s]\n", strings.Join(parts, "; ")))
}

// PlanStepAI is the decoded AI plan step payload (skillId refers to a path step).
type PlanStepAI struct {
	SkillID      int    `json:"skillId"`
	StudyFocus   string `json:"studyFocus"`
	Exercise     string `json:"exercise"`
	MasteryCheck string `json:"masteryCheck"`
}

// PlanAIPayload is the decoded AI plan payload.
type PlanAIPayload struct {
	Summary          string       `json:"summary"`
	Steps            []PlanStepAI `json:"steps"`
	MiniProject      string       `json:"miniProject"`
	MasteryCheck     string       `json:"masteryCheck"`
	NextStepGuidance string       `json:"nextStepGuidance"`
}

// SuggestionAI is the decoded AI suggestion payload.
type SuggestionAI struct {
	SkillID   int    `json:"skillId"`
	Rationale string `json:"rationale"`
}

// SuggestionsAIPayload is the decoded AI suggestions payload.
type SuggestionsAIPayload struct {
	Suggestions []SuggestionAI `json:"suggestions"`
}

// ReplanAIPayload is the decoded AI replan payload.
type ReplanAIPayload struct {
	Summary   string `json:"summary"`
	Impact    string `json:"impact"`
	NextFocus string `json:"nextFocus"`
}
