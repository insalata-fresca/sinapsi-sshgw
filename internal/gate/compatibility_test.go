package gate

import "testing"

func TestGoOnlyInvalidUTF8(t *testing.T) {
	invalid := "/var/log/\xff"
	for _, check := range []struct{ got, want string }{
		{ValidateConnectionName(&invalid), "connectionName contains invalid UTF-8"},
		{ValidateCommand(&invalid), "cmdString contains invalid UTF-8"},
		{ValidatePath(&invalid, "remotePath"), "remotePath contains invalid UTF-8"},
		{ValidateDirectory(&invalid), "directory contains invalid UTF-8"},
		{Sanitize(invalid), "[redacted]"},
	} {
		if check.got != check.want {
			t.Errorf("invalid UTF-8 result = %q, want %q", check.got, check.want)
		}
	}
	policy := mustPolicy(t, nil)
	if canonical, refusal := policy.Evaluate(invalid); canonical != "" || refusal != "remotePath contains invalid UTF-8" {
		t.Errorf("Evaluate(invalid UTF-8) = (%q, %q)", canonical, refusal)
	}
	if result := NewAuthorizer(policy).Authorize("cat " + invalid); result != deny("command contains invalid UTF-8") {
		t.Errorf("Authorize(invalid UTF-8) = %#v", result)
	}
	if _, err := NewReadFilePolicy(&PolicyConfig{Allow: []string{invalid}}); err == nil {
		t.Error("invalid UTF-8 glob was accepted")
	}
}

func TestGlobEscapesRegexSyntax(t *testing.T) {
	policy := mustPolicy(t, &PolicyConfig{Allow: []string{"/literal/(a)\\1", "/literal/(?=x)"}})
	for _, tc := range []struct {
		path  string
		allow bool
	}{
		{"/literal/(a)\\1", true},
		{"/literal/aa", false},
		{"/literal/(?=x)", false},
		{"/literal/(z=x)", true},
		{"/literal/x", false},
	} {
		_, refusal := policy.Evaluate(tc.path)
		if (refusal == "") != tc.allow {
			t.Errorf("Evaluate(%q) = %q, want allow=%v", tc.path, refusal, tc.allow)
		}
	}
}
