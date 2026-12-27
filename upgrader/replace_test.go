package main

import "testing"

func TestHelperNameUsesTheComposeProject(t *testing.T) {
	if got := helperName("meta-home"); got != "meta-home-upgrader-replace" {
		t.Fatalf("helper name = %q", got)
	}
}

func TestRunReplaceRejectsAMissingBuildNumber(t *testing.T) {
	if code := runReplace(nil); code == 0 {
		t.Fatal("expected replace to reject a missing build number")
	}
	if code := runReplace([]string{"latest"}); code == 0 {
		t.Fatal("expected replace to reject a non-numeric build")
	}
}
