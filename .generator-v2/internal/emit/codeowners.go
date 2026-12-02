package emit

import (
	"fmt"
	"os"
	"regexp"
	"strings"

	"github.com/terraform-providers/terraform-provider-datadog/generator/internal/model"
)

// DefaultCodeownersOwner is the team assigned to newly generated resources and
// data sources when no existing CODEOWNERS rule covers them.
const DefaultCodeownersOwner = "@DataDog/api-reliability"

// codeownersSweeperAnchor marks the boundary immediately after the framework
// resource/data-source rules in .github/CODEOWNERS.
const codeownersSweeperAnchor = "# Resource-specific sweepers"

// CodeownersArtifact identifies one generated resource or data source whose
// CODEOWNERS coverage should be ensured.
type CodeownersArtifact struct {
	Name string
	Kind model.ArtifactKind
}

func (a CodeownersArtifact) sourceRelPath() string {
	if a.Kind == model.ArtifactKindResource {
		return "datadog/fwprovider/resource_datadog_" + a.Name + ".go"
	}
	return "datadog/fwprovider/data_source_datadog_" + a.Name + ".go"
}

type codeownersRule struct {
	pattern string
	owners  []string
	re      *regexp.Regexp
}

// SyncCodeowners ensures every generated artifact in artifacts has an owning
// team in the CODEOWNERS file at path. Artifacts already matched by a rule with
// at least one owner are left untouched; unowned artifacts get
// datadog/**/*datadog_<name>* and examples/**/datadog_<name>* entries owned by
// DefaultCodeownersOwner.
func SyncCodeowners(path string, artifacts []CodeownersArtifact, check bool) (model.ArtifactStatus, error) {
	if len(artifacts) == 0 {
		return model.ArtifactStatusUnchanged, nil
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		return model.ArtifactStatusFailed, err
	}

	rules := parseCodeowners(string(raw))
	var additions []string

	for _, a := range artifacts {
		if a.Name == "" {
			continue
		}
		if hasCodeowner(rules, a.sourceRelPath()) {
			continue
		}

		resPattern := "datadog/**/*datadog_" + a.Name + "*"
		exPattern := "examples/**/datadog_" + a.Name + "*"
		additions = append(additions,
			formatCodeownersLine(resPattern, DefaultCodeownersOwner),
			formatCodeownersLine(exPattern, DefaultCodeownersOwner),
		)

		// Record the new rules in-memory so a resource and data source sharing
		// the same name in a single run do not emit duplicate entries.
		for _, p := range []string{resPattern, exPattern} {
			if re, compileErr := compileCodeownersPattern(p); compileErr == nil {
				rules = append(rules, codeownersRule{
					pattern: p,
					owners:  []string{DefaultCodeownersOwner},
					re:      re,
				})
			}
		}
	}

	if len(additions) == 0 {
		return model.ArtifactStatusUnchanged, nil
	}

	updated := insertCodeownersLines(string(raw), additions)
	return WriteFile(path, []byte(updated), check)
}

func formatCodeownersLine(pattern, owner string) string {
	return fmt.Sprintf("%-50s %s", pattern, owner)
}

func parseCodeowners(content string) []codeownersRule {
	var rules []codeownersRule
	for line := range strings.SplitSeq(content, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		// Strip inline comments that are preceded by whitespace.
		if idx := strings.Index(trimmed, " #"); idx != -1 {
			trimmed = strings.TrimSpace(trimmed[:idx])
		}
		fields := strings.Fields(trimmed)
		if len(fields) == 0 {
			continue
		}
		re, err := compileCodeownersPattern(fields[0])
		if err != nil {
			continue
		}
		rules = append(rules, codeownersRule{
			pattern: fields[0],
			owners:  fields[1:],
			re:      re,
		})
	}
	return rules
}

func hasCodeowner(rules []codeownersRule, relPath string) bool {
	// GitHub CODEOWNERS evaluates rules bottom-to-top (last match wins).
	for i := len(rules) - 1; i >= 0; i-- {
		if rules[i].re.MatchString(relPath) {
			return len(rules[i].owners) > 0
		}
	}
	return false
}

func compileCodeownersPattern(pattern string) (*regexp.Regexp, error) {
	dirOnly := strings.HasSuffix(pattern, "/")
	anchored := strings.HasPrefix(pattern, "/")
	if anchored {
		pattern = pattern[1:]
	} else if strings.Contains(strings.TrimSuffix(pattern, "/"), "/") {
		anchored = true
	}

	var b strings.Builder
	if anchored {
		b.WriteByte('^')
	} else {
		b.WriteString("(?:^|/)")
	}

	for i := 0; i < len(pattern); {
		switch {
		case strings.HasPrefix(pattern[i:], "**/"):
			b.WriteString("(?:.*/)?")
			i += 3
		case strings.HasPrefix(pattern[i:], "**"):
			b.WriteString(".*")
			i += 2
		case pattern[i] == '*':
			b.WriteString("[^/]*")
			i++
		case pattern[i] == '?':
			b.WriteString("[^/]")
			i++
		default:
			b.WriteString(regexp.QuoteMeta(pattern[i : i+1]))
			i++
		}
	}

	if dirOnly {
		b.WriteString(".*$")
	} else {
		b.WriteByte('$')
	}
	return regexp.Compile(b.String())
}

func insertCodeownersLines(content string, additions []string) string {
	lines := strings.Split(content, "\n")
	anchorIdx := -1
	for i, line := range lines {
		if strings.TrimSpace(line) == codeownersSweeperAnchor {
			anchorIdx = i
			break
		}
	}

	if anchorIdx == -1 {
		if content != "" && !strings.HasSuffix(content, "\n") {
			content += "\n"
		}
		return content + strings.Join(additions, "\n") + "\n"
	}

	// Insert before any blank lines immediately preceding the anchor so the
	// new entries stay grouped with the framework resource/data-source block.
	insertAt := anchorIdx
	for insertAt > 0 && strings.TrimSpace(lines[insertAt-1]) == "" {
		insertAt--
	}

	out := make([]string, 0, len(lines)+len(additions))
	out = append(out, lines[:insertAt]...)
	out = append(out, additions...)
	out = append(out, lines[insertAt:]...)
	return strings.Join(out, "\n")
}
