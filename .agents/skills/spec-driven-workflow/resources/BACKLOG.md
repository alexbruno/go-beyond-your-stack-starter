# Product Backlog & Demand: <Project or Initiative>

- **Product Owner**: <author or agent>
- **Product Goal**: <Overarching outcome or product objective>
- **Last Updated**: <YYYY-MM-DD>

## Product Backlog

Prioritized list of product evolutions, features, bug reports, and improvements before entering downstream engineering (`SPEC.md`).

| Order | ID | Title | Type | Class of Service | Status | Change | Value / Impact |
| :--- | :--- | :--- | :--- | :--- | :--- | :--- | :--- |
| 1 | B1 | <Short item title> | Feature \| Bug \| Improvement | Expedite \| Fixed Date \| Standard \| Intangible | Ready \| Refining \| Idea \| In Downstream \| Done | — *(or [`<change-slug>/`](./<change-slug>/))* | <Why this matters to users/business> |
| 2 | B2 | <Short item title> | Feature \| Bug \| Improvement | Standard | Idea | — | <Why this matters to users/business> |

---

## Active Demand Brief: <ID - Short Title>

> Complete this section when an item is refined to `Ready` for handoff to the Architect (`workflow/<change-slug>/SPEC.md`).

- **Backlog ID**: `<B1>`
- **Change Directory**: — *(linked by Architect as [`<change-slug>/`](./<change-slug>/) when pulled into downstream)*
- **Type**: Feature | Bug Fix | Enhancement
- **Class of Service**: Expedite | Fixed Date | Standard | Intangible
- **Target Release / Urgency**: <e.g., Immediate hotfix, Next sprint, Q4 milestone>

### User Problem & Business Value

Describe who is affected, what problem or opportunity exists, and what measurable product or user outcome we want to achieve.

### User Story / Job-to-be-Done

- **As a** <user role or persona>,
- **I want** <capability or behavior>,
- **So that** <expected benefit or outcome>.

### Bug Impact & Observed Behavior (For Bug Fixes)

- **User-Observed Behavior**: <What happens today from the user's perspective>
- **Expected Behavior**: <What should happen instead>
- **Business / Customer Impact**: <Severity, affected users, workarounds>

### Supporting Assets & Evidence (Optional)

Store screenshots (including annotated captures), mockups, or supporting files in `workflow/assets/` and link them here:

- ![<Short description>](./assets/<filename>) — <What this image or file highlights>

### Product Acceptance Expectations

- [ ] <High-level outcome observable by a user or stakeholder>
- [ ] <High-level outcome observable by a user or stakeholder>

### Out of Scope

- <Explicitly excluded capability or deferred evolution>

### Definition of Ready (DoR)

- [ ] Problem and user value are clear without prescribing technical implementation.
- [ ] Priority and class of service are explicit.
- [ ] Product acceptance expectations are testable at a behavioral level.
- [ ] Open product questions are resolved or explicitly flagged.
