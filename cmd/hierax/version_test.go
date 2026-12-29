package main

import (
	"os"
	"regexp"
	"testing"
)

func TestTheSkillAsksForThisVersion(t *testing.T) {
	if text, ok, err := command([]string{"version"}); !ok || err != nil || text != version+"\n" {
		t.Errorf("version = %q, %v, %v", text, ok, err)
	}
	b, err := os.ReadFile("../../.claude/skills/hierax/SKILL.md")
	if err != nil {
		t.Fatal(err)
	}
	found := regexp.MustCompile(`v\d+\.\d+\.\d+`).FindAllString(string(b), -1)
	if len(found) == 0 {
		t.Error("the skill does not say which version it needs")
	}
	for _, v := range found {
		if v != version {
			t.Errorf("the skill asks for %s, and this is %s", v, version)
		}
	}
}
