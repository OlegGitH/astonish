package api

import "testing"

func TestSkillValidationCooldownIsPerOrganization(t *testing.T) {
	resetSkillValidationRateLimit(t)

	recordSkillValidation("org-a", "general", "team", "pr-review")

	if canValidateSkill("org-a", "general", "team", "pr-review") {
		t.Fatal("the validated skill must be in cooldown for its own team")
	}
	if canValidateSkill("org-a", "general", "", "pr-review") {
		t.Fatal("the default scope is team and must share the cooldown")
	}
	if !canValidateSkill("org-b", "general", "team", "pr-review") {
		t.Fatal("a team with the same slug in another organization must not share the cooldown")
	}
	if !canValidateSkill("org-a", "research", "team", "pr-review") {
		t.Fatal("another team in the same organization must not share the cooldown")
	}
}
