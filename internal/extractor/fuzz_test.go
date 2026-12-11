// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Linux Foundation

package extractor

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode"
)

// These pattern literals are copied from configs/default-patterns.yaml.
var packageJSONFuzzPatterns = []string{
	`"version":\s*"([^"]+)"`,
	`"version"\s*:\s*"([^"]+)"`,
}

var pomXMLFuzzPatterns = []string{
	`<project>[\s\S]*?<version>([^<]+)</version>`,
	`<version>([^<]+)</version>`,
	`<version>\s*([^<\s]+)\s*</version>`,
}

func FuzzPyprojectVersion(f *testing.F) {
	for header := range 4 {
		for _, quotedKey := range []bool{false, true} {
			f.Add(uint32(1), uint32(2), uint32(3), uint32(4), uint32(5),
				uint8(header), quotedKey, `[project]`+"\nversion = \"1.2.3\"")
		}
	}
	f.Add(uint32(1), uint32(2), uint32(3), uint32(4), uint32(5),
		uint8(0), false, "[tool.x]\nd = \"\"\"\n[project]\nversion = \"6.6.6\"\n\"\"\"")

	f.Fuzz(func(t *testing.T, major, minor, patch, before, after uint32,
		headerChoice uint8, quotedKey bool, raw string) {
		path := filepath.Join(t.TempDir(), "pyproject.toml")
		extractor := New(nil)

		if len(raw) <= maxFileSizeLimit {
			writeFuzzFile(t, path, raw)
			actual, _, err := extractor.extractVersionFromFile(path, nil)
			if err != nil {
				t.Fatalf("extractFromPyprojectToml returned an error: %v", err)
			}
			if !pyprojectRawResultOracle(raw, actual) {
				t.Fatalf("pyproject extraction returned %q outside the input", actual)
			}
		}

		headers := []string{
			"[project]", "[ project ]", "[project] # c", `["project"]`,
		}
		header := headers[int(headerChoice)%len(headers)]
		key := "version"
		if quotedKey {
			key = `"version"`
		}
		expected := fmt.Sprintf("%d.%d.%d", major, minor, patch)
		content := fmt.Sprintf("[tool.before]\ncount = %d\n\n%s\n%s = %q\n\n"+
			"[tool.after]\ncount = %d\n", before, header, key, expected, after)
		writeFuzzFile(t, path, content)

		actual, _, err := extractor.extractVersionFromFile(path, nil)
		if err != nil {
			t.Fatalf("extractFromPyprojectToml returned an error: %v", err)
		}
		if !pyprojectVersionOracle(expected, actual) {
			t.Fatalf("pyproject extraction returned %q, want %q", actual, expected)
		}
	})
}

func FuzzManifestVersionPatterns(f *testing.F) {
	f.Add(uint32(1), uint32(2), uint32(3), false, `{"name":"x","version":"1.2.3"}`)
	f.Add(uint32(1), uint32(2), uint32(3), true, "<project xmlns=\"x\">\n<version>v1.2.3</version>\n</project>")
	f.Add(uint32(2), uint32(3), uint32(4), true, `{"version":"v2.3.4"}`)

	f.Fuzz(func(t *testing.T, major, minor, patch uint32, withVPrefix bool, raw string) {
		path := filepath.Join(t.TempDir(), "manifest")
		extractor := New(nil)

		if len(raw) < bufio.MaxScanTokenSize {
			writeFuzzFile(t, path, raw)
			for _, patterns := range [][]string{
				packageJSONFuzzPatterns,
				pomXMLFuzzPatterns,
			} {
				actual, _, err := extractor.extractVersionWithPatterns(path, patterns)
				if err != nil {
					t.Fatalf("extractVersionWithPatterns returned an error: %v", err)
				}
				if !manifestRawResultOracle(raw, actual) {
					t.Fatalf("pattern extraction returned %q outside the input", actual)
				}
			}
		}

		expected := fmt.Sprintf("%d.%d.%d", major, minor, patch)
		prefix := ""
		if withVPrefix {
			prefix = "v"
		}
		version := prefix + expected
		writeFuzzFile(t, path, fmt.Sprintf(`{"name":"x","version":%q}`, version))
		actual, _, err := extractor.extractVersionWithPatterns(path, packageJSONFuzzPatterns)
		if err != nil {
			t.Fatalf("package.json pattern extraction returned an error: %v", err)
		}
		if !manifestVersionOracle(expected, actual) {
			t.Fatalf("package.json extraction returned %q, want %q", actual, expected)
		}

		writeFuzzFile(t, path, fmt.Sprintf(
			"<project xmlns=\"x\">\n<version>%s</version>\n</project>", version))
		actual, _, err = extractor.extractVersionWithPatterns(path, pomXMLFuzzPatterns)
		if err != nil {
			t.Fatalf("pom.xml pattern extraction returned an error: %v", err)
		}
		if !manifestVersionOracle(expected, actual) {
			t.Fatalf("pom.xml extraction returned %q, want %q", actual, expected)
		}
	})
}

func writeFuzzFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatalf("write fuzz input: %v", err)
	}
}

func pyprojectRawResultOracle(content, version string) bool {
	if version == "" {
		return true
	}
	return strings.Contains(content, version) &&
		strings.IndexFunc(version, unicode.IsSpace) == -1
}

func pyprojectVersionOracle(expected, actual string) bool {
	return expected == actual
}

func manifestRawResultOracle(content, version string) bool {
	return pyprojectRawResultOracle(content, version)
}

func manifestVersionOracle(expected, actual string) bool {
	return expected == actual
}

func TestExtractorFuzzOraclesRejectWrongResults(t *testing.T) {
	if pyprojectRawResultOracle(`[project] version = "1.2.3"`, "2.3.4") {
		t.Fatal("pyproject raw-result oracle accepted a version outside the input")
	}
	if pyprojectVersionOracle("1.2.3", "") {
		t.Fatal("pyproject round-trip oracle accepted a missing result")
	}
	if manifestRawResultOracle(`{"version":"1.2.3"}`, "1. 2.3") {
		t.Fatal("manifest raw-result oracle accepted whitespace in the version")
	}
	if manifestVersionOracle("1.2.3", "2.3.4") {
		t.Fatal("manifest round-trip oracle accepted the wrong version")
	}
}
