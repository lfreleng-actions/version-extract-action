// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Linux Foundation

package extractor

import (
	"path/filepath"
	"regexp"
	"strings"
)

// Patterns used when parsing pyproject.toml. Both are constants, so they
// are resolved once rather than per line or per candidate file.
const projectVersionPattern = `^(?:version|"version"|'version')\s*=\s*["']([^"']+)["']`

var projectSectionPattern = regexp.MustCompile(`^\[\s*(?:project|"project"|'project')\s*\]\s*(?:#.*)?$`)

var dunderVersionPatterns = []string{`__version__\s*=\s*["']([^"']+)["']`}

// dunderVersionFile is the conventional Python module holding __version__.
const dunderVersionFile = "__version__.py"

// extractFromPyprojectToml handles pyproject.toml with section-aware parsing
func (e *VersionExtractor) extractFromPyprojectToml(filePath string) (string, string, error) {
	fileContent, err := fileReader.ReadFileContent(filePath, false)
	if err != nil {
		return "", "", err
	}

	// Matches lines like: version = "1.2.3" or version = '1.2.3'. Using a
	// regex avoids false matches such as "version_info" or "versioning".
	versionRe, err := getCompiledRegex(projectVersionPattern)
	if err != nil {
		return "", "", err
	}

	inProjectSection := false
	multilineString := ""

	for remaining := fileContent; len(remaining) > 0; {
		if multilineString == "" {
			remaining = strings.TrimLeft(remaining, " \t\r\n")
			if len(remaining) == 0 {
				break
			}
		}
		line, rest, hasNextLine := strings.Cut(remaining, "\n")
		trimmed := strings.TrimSpace(line)

		if multilineString == "" && strings.HasPrefix(trimmed, "[") {
			// Only the direct [project] section should be processed, not subtables
			// [project] = true (we want this)
			// [project.dependencies] = false (subtable, skip)
			// [tool.something] = false (different section, skip)
			inProjectSection = projectSectionPattern.MatchString(trimmed)
		} else if multilineString == "" && inProjectSection && !strings.HasPrefix(trimmed, "#") {
			matches := versionRe.FindStringSubmatch(trimmed)
			if len(matches) == 2 {
				version := matches[1]
				if version != "" && e.isValidVersion(version) {
					return version, "[project] section version", nil
				}
			}
		}

		multilineString = nextTOMLMultilineString(line, multilineString)
		if !hasNextLine {
			break
		}
		remaining = rest
	}

	// If no version found in [project] section, try to find __version__.py files
	// Limit search to prevent performance issues in large projects
	projectDir := filepath.Dir(filePath)
	versionFiles := []string{
		filepath.Join(projectDir, dunderVersionFile),
		filepath.Join(projectDir, "src", "*", dunderVersionFile),
		filepath.Join(projectDir, "*", dunderVersionFile),
	}

	filesChecked := 0
	for _, pattern := range versionFiles {
		matches, err := filepath.Glob(pattern)
		if err != nil {
			continue
		}
		for _, versionFile := range matches {
			// Enforce maximum files to check to prevent performance issues
			if filesChecked >= maxVersionFilesToCheck {
				break
			}
			filesChecked++

			// extractVersionWithPatterns rather than extractVersionFromFile:
			// the latter routes any file whose basename is "pyproject.toml"
			// back into the section-aware parser above.
			if version, _, err := e.extractVersionWithPatterns(versionFile, dunderVersionPatterns); err == nil && version != "" {
				return version, dunderVersionFile, nil
			}
		}
		// Break outer loop if limit reached
		if filesChecked >= maxVersionFilesToCheck {
			break
		}
	}

	return "", "", nil
}

func nextTOMLMultilineString(line, delimiter string) string {
	for i := 0; i < len(line); {
		if delimiter != "" {
			if delimiter == `"""` && line[i] == '\\' {
				i += 2
				continue
			}
			if line[i] == delimiter[0] {
				end := i + 1
				for end < len(line) && line[end] == delimiter[0] {
					end++
				}
				if end-i >= 3 {
					// TOML allows one or two quote characters immediately
					// before a multiline string's closing delimiter.
					delimiter = ""
					i = end
					continue
				}
				i = end
				continue
			}
			i++
			continue
		}

		switch line[i] {
		case '#':
			return ""
		case '"', '\'':
			quote := line[i]
			if i+2 < len(line) && line[i+1] == quote && line[i+2] == quote {
				delimiter = line[i : i+3]
				i += 3
				continue
			}

			i++
			for i < len(line) {
				if quote == '"' && line[i] == '\\' {
					i += 2
					continue
				}
				if line[i] == quote {
					i++
					break
				}
				i++
			}
		default:
			i++
		}
	}

	return delimiter
}
