package emit

import (
	"fmt"
	"os"
	"regexp"
	"strings"

	"github.com/terraform-providers/terraform-provider-datadog/generator/internal/model"
)

const (
	defaultCodeownersOwner  = "@DataDog/api-reliability"
	codeownersSweeperAnchor = "# Resource-specific sweepers"
)

// CodeownersArtifact identifies a generated resource or data source for CODEOWNERS coverage.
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
	pattern  string
	owners   []string
	compiled bool
	re       *regexp.Regexp
}

func (r *codeownersRule) match(relPath string) bool {
	if !r.compiled {
		r.compiled = true
		r.re, _ = compileCodeownersPattern(r.pattern)
	}
	return r.re != nil && r.re.MatchString(relPath)
}

// SyncCodeowners ensures every artifact in artifacts has an owner in the
// CODEOWNERS file at path, adding @DataDog/api-reliability entries for any
// unowned resource or data source.
func SyncCodeowners(path string, artifacts []CodeownersArtifact, check bool) (model.ArtifactStatus, error) {
	if len(artifacts) == 0 {
		return model.ArtifactStatusUnchanged, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return model.ArtifactStatusFailed, err
	}

	rules := parseCodeowners(string(raw))
	seen := make(map[string]bool, len(artifacts))
	var additions []string

	for _, a := range artifacts {
		if a.Name == "" || seen[a.Name] {
			continue
		}
		seen[a.Name] = true
		if hasCodeowner(rules, a.sourceRelPath()) {
			continue
		}
		additions = append(additions,
			fmt.Sprintf("%-50s %s", "datadog/**/*datadog_"+a.Name+"*", defaultCodeownersOwner),
			fmt.Sprintf("%-50s %s", "examples/**/datadog_"+a.Name+"*", defaultCodeownersOwner),
		)
	}
	if len(additions) == 0 {
		return model.ArtifactStatusUnchanged, nil
	}

	return writeContent(path, []byte(insertCodeownersLines(string(raw), additions)), raw, check)
}

func parseCodeowners(content string) []codeownersRule {
	var rules []codeownersRule
	for line := range strings.SplitSeq(content, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 || strings.HasPrefix(fields[0], "#") {
			continue
		}
		owners := fields[1:]
		for i, f := range owners {
			if strings.HasPrefix(f, "#") {
				owners = owners[:i]
				break
			}
		}
		rules = append(rules, codeownersRule{pattern: fields[0], owners: owners})
	}
	return rules
}

func hasCodeowner(rules []codeownersRule, relPath string) bool {
	for i := len(rules) - 1; i >= 0; i-- {
		if rules[i].match(relPath) {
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
	block := strings.Join(additions, "\n") + "\n"
	if before, after, ok := strings.Cut(content, codeownersSweeperAnchor); ok {
		return strings.TrimRight(before, "\n") + "\n" + block + "\n" + codeownersSweeperAnchor + after
	}
	if content != "" && !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	return content + block
}
