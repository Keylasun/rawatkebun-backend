package main

import "testing"

func TestUsernameRegex(t *testing.T) {
	valid := []string{"demo", "zahra_01", "Keyla_Sun48", "abc"}
	for _, u := range valid {
		if !usernameRegex.MatchString(u) {
			t.Errorf("expected valid username %q", u)
		}
	}

	invalid := []string{"ab", "user name", "user-name", "user@mail", ""}
	for _, u := range invalid {
		if usernameRegex.MatchString(u) {
			t.Errorf("expected invalid username %q", u)
		}
	}
}

func TestEmailRegex(t *testing.T) {
	valid := []string{"demo@rawatkebun.id", "keyla.sun@ulbi.ac.id"}
	for _, e := range valid {
		if !emailRegex.MatchString(e) {
			t.Errorf("expected valid email %q", e)
		}
	}

	invalid := []string{"demo", "demo@", "@rawatkebun.id", "demo @mail.com"}
	for _, e := range invalid {
		if emailRegex.MatchString(e) {
			t.Errorf("expected invalid email %q", e)
		}
	}
}
