// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Linux Foundation

package git

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"unicode"
)

func FuzzCleanVersionFromTag(f *testing.F) {
	f.Add(uint32(1), uint32(2), uint32(3), uint32(1), false, "version-1.2.3")
	f.Add(uint32(1), uint32(2), uint32(3), uint32(1), false, "ver-1.2.3")
	f.Add(uint32(1), uint32(2), uint32(3), uint32(1), false, "v-1.2.3")
	f.Add(uint32(1), uint32(2), uint32(3), uint32(1), false, "vrelease-1.2.3")
	f.Add(uint32(2), uint32(3), uint32(4), uint32(5), true, "  RELEASE-2.3.4  ")

	f.Fuzz(func(t *testing.T, major, minor, patch, rc uint32, prerelease bool, tag string) {
		extractor := New("")
		version := fmt.Sprintf("%d.%d.%d", major, minor, patch)
		if prerelease {
			version += fmt.Sprintf("-rc.%d", rc)
		}

		prefixes := []string{
			"release-", "rel-", "release/", "rel/", "version-", "ver-", "v-",
			"vrelease-", "", "v", "V",
		}
		for _, prefix := range prefixes {
			for _, variant := range []string{prefix, strings.ToUpper(prefix)} {
				input := " \t" + variant + version + "\n "
				actual := extractor.cleanVersionFromTag(input)
				if !tagRoundTripOracle(version, actual) {
					t.Fatalf("cleanVersionFromTag(%q) = %q, want %q",
						input, actual, version)
				}
			}
		}

		cleaned := extractor.cleanVersionFromTag(tag)
		accepted, err := extractor.isValidVersionTag(cleaned)
		if !tagValidationOracle(err) {
			t.Fatalf("isValidVersionTag(%q) returned an error: %v", cleaned, err)
		}
		fixedPoint := extractor.cleanVersionFromTag(cleaned) == cleaned
		if !tagCleaningOracle(tag, cleaned, accepted, fixedPoint) {
			t.Fatalf("cleanVersionFromTag(%q) = %q violates the accepted-tag contract",
				tag, cleaned)
		}
	})
}

func tagRoundTripOracle(expected, actual string) bool {
	return expected == actual
}

func tagCleaningOracle(tag, cleaned string, accepted, fixedPoint bool) bool {
	if !accepted {
		return true
	}
	if cleaned == "" || !strings.Contains(tag, cleaned) || !fixedPoint {
		return false
	}
	if cleaned[0] < '0' || cleaned[0] > '9' {
		return false
	}
	return strings.IndexFunc(cleaned, unicode.IsSpace) == -1
}

func tagValidationOracle(err error) bool {
	return err == nil
}

func TestTagFuzzOraclesRejectWrongResults(t *testing.T) {
	if tagRoundTripOracle("1.2.3", "ersion-1.2.3") {
		t.Fatal("round-trip oracle accepted a damaged version")
	}
	if tagCleaningOracle("release-1.2.3", "ersion-1.2.3", true, true) {
		t.Fatal("accepted-tag oracle accepted a result that does not start with a digit")
	}
	if tagValidationOracle(errors.New("pattern compilation failed")) {
		t.Fatal("validation oracle accepted an error")
	}
}
