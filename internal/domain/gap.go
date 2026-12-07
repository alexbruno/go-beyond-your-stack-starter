package domain

import (
	"sort"
	"strings"
)

// gapResult holds the computed gap sets.
type gapResult struct {
	Automatic []*Skill
	Added     []*Skill
	Removed   []*Skill
	Effective []*Skill
}

// byDepthNameID sorts skills by depth asc, then lowercase name asc, then ID asc.
type byDepthNameID struct {
	skills []*Skill
	depth  map[int]int
}

func (s byDepthNameID) Len() int      { return len(s.skills) }
func (s byDepthNameID) Swap(i, j int) { s.skills[i], s.skills[j] = s.skills[j], s.skills[i] }
func (s byDepthNameID) Less(i, j int) bool {
	a, b := s.skills[i], s.skills[j]
	da := s.depth[a.ID]
	db := s.depth[b.ID]
	if da != db {
		return da < db
	}
	na := strings.ToLower(a.Name)
	nb := strings.ToLower(b.Name)
	if na != nb {
		return na < nb
	}
	return a.ID < b.ID
}

// sortSkills orders skills deterministically per SPEC §7.5.
func sortSkills(skills []*Skill, depth map[int]int) []*Skill {
	out := make([]*Skill, len(skills))
	copy(out, skills)
	sort.Sort(byDepthNameID{skills: out, depth: depth})
	return out
}

// AutomaticGap computes the automatic gap per SPEC §7:
// automatic = (targetSkills ∪ all ancestors of each target) − profileSkills.
func AutomaticGap(tax *Taxonomy, targetSkills []int, profileSkills map[int]struct{}) []*Skill {
	need := make(map[int]struct{})
	depth := make(map[int]int)
	var addWithAncestors func(id int)
	addWithAncestors = func(id int) {
		if _, ok := need[id]; ok {
			return
		}
		need[id] = struct{}{}
		if d, ok := tax.Depth(id); ok {
			depth[id] = d
		}
		s := tax.SkillByID(id)
		if s == nil || s.ParentID == nil {
			return
		}
		// Defensive ancestor walk with visited set (taxonomy is acyclic).
		visited := make(map[int]struct{})
		cur := id
		for {
			p := s.ParentID
			if p == nil {
				return
			}
			if _, ok := visited[*p]; ok {
				return
			}
			visited[cur] = struct{}{}
			if _, ok := need[*p]; !ok {
				need[*p] = struct{}{}
				if d, ok := tax.Depth(*p); ok {
					depth[*p] = d
				}
			}
			cur = *p
			s = tax.SkillByID(cur)
			if s == nil {
				return
			}
		}
	}

	for _, id := range targetSkills {
		addWithAncestors(id)
	}

	var result []*Skill
	for id := range need {
		if _, owned := profileSkills[id]; owned {
			continue
		}
		result = append(result, tax.SkillByID(id))
	}
	return sortSkills(result, depth)
}

// EffectiveGap computes the effective gap per SPEC §7:
// effective = ((automatic ∪ added) − removed) − profileSkills.
func EffectiveGap(tax *Taxonomy, automatic []*Skill, added, removed []int, profileSkills map[int]struct{}) []*Skill {
	autoIDs := make(map[int]struct{}, len(automatic))
	depth := make(map[int]int)
	for _, s := range automatic {
		autoIDs[s.ID] = struct{}{}
		if d, ok := tax.Depth(s.ID); ok {
			depth[s.ID] = d
		}
	}

	effective := make(map[int]struct{})
	for id := range autoIDs {
		if _, owned := profileSkills[id]; !owned {
			effective[id] = struct{}{}
		}
	}
	for _, id := range added {
		if _, owned := profileSkills[id]; !owned {
			effective[id] = struct{}{}
			if s := tax.SkillByID(id); s != nil {
				if d, ok := tax.Depth(id); ok {
					depth[id] = d
				}
			}
		}
	}
	for _, id := range removed {
		delete(effective, id)
	}

	result := make([]*Skill, 0, len(effective))
	for id := range effective {
		result = append(result, tax.SkillByID(id))
	}
	return sortSkills(result, depth)
}

// Gap computes both automatic and effective gap, resolving added/removed IDs
// to Skill objects. The added/removed echoed in the response are the
// normalized (disjoint) override sets resolved to skills.
func Gap(tax *Taxonomy, targetSkills []int, added, removed []int, profileSkills map[int]struct{}) (automatic, addedResolved, removedResolved, effective []*Skill) {
	depth := make(map[int]int)
	automatic = AutomaticGap(tax, targetSkills, profileSkills)
	for _, s := range automatic {
		if d, ok := tax.Depth(s.ID); ok {
			depth[s.ID] = d
		}
	}

	// Keep the echoed override sets disjoint (removal wins) per SPEC §7.
	addedNorm, removedNorm := NormalizeOverrides(added, removed)
	addedResolved = resolveSkills(tax, addedNorm, depth)
	removedResolved = resolveSkills(tax, removedNorm, depth)

	// SPEC §7.1: no goal (no target skills) ⇒ automatic and effective are empty.
	// added/removed are still echoed so the UI can render them and the user can
	// reverse the decision, but effective must be empty without a goal.
	if len(targetSkills) == 0 {
		automatic = []*Skill{}
		effective = []*Skill{}
		return
	}

	effective = EffectiveGap(tax, automatic, addedNorm, removedNorm, profileSkills)
	return
}

func resolveSkills(tax *Taxonomy, ids []int, depth map[int]int) []*Skill {
	seen := make(map[int]struct{}, len(ids))
	var out []*Skill
	for _, id := range ids {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		s := tax.SkillByID(id)
		if s == nil {
			continue
		}
		if d, ok := tax.Depth(id); ok {
			depth[id] = d
		}
		out = append(out, s)
	}
	sort.Sort(byDepthNameID{skills: out, depth: depth})
	return out
}
