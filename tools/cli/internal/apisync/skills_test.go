package apisync_test

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/MarekBleschke/dola/tools/cli/internal/cli"
)

// TestTheSkillsNameCommandsThatExist reads the commands in the backticks of
// Ziva's skills and of the CLI's setup guide, such as `plans get`.
func TestTheSkillsNameCommandsThatExist(t *testing.T) {
	names, nouns := []string{}, []string{}
	for _, command := range cli.Commands() {
		noun, _, _ := strings.Cut(command.Name, " ")
		names, nouns = append(names, command.Name), append(nouns, noun)
	}
	slices.Sort(nouns)
	mention := regexp.MustCompile("(?:`|ziva-cli )((?:" + strings.Join(slices.Compact(nouns), "|") + ") [a-z][a-z-]*)")

	ziva := filepath.FromSlash("../../../../apps/ziva")
	files, err := filepath.Glob(filepath.Join(ziva, ".agents", "skills", "*", "*.md"))
	if err != nil {
		t.Fatal(err)
	}
	found := 0
	for _, file := range append(files, filepath.Join(ziva, "docs", "agent-cli.md")) {
		text, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, match := range mention.FindAllStringSubmatch(string(text), -1) {
			found++
			if !slices.Contains(names, match[1]) {
				t.Errorf("%s names %q, which is no command", filepath.Base(file), match[1])
			}
		}
	}
	if found == 0 {
		t.Error("found no commands in the skills")
	}
}
