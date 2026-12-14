package sysdeflang

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// The spec and the README state the version in prose. They must agree with VERSION.
func TestDocsStateTheSharedVersion(t *testing.T) {
	if !regexp.MustCompile(`^\d+\.\d+\.\d+$`).MatchString(Version) {
		t.Fatalf("VERSION is %q, want MAJOR.MINOR.PATCH", Version)
	}
	for file, phrase := range map[string]string{
		"SPEC.md":   "This is version " + Version + " of",
		"README.md": "currently version " + Version + ".",
	} {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(raw), phrase) {
			t.Errorf("%s does not say %q", file, phrase)
		}
	}
}
