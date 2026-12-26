package sshgw

import (
	"strings"
	"testing"
)

func TestSshgwErrorsTests(t *testing.T) {
	cases := []struct{ input, want string }{
		{"boom:\n-----BEGIN RSA PRIVATE KEY-----\nMIIEowIBAAKCAQEA\n-----END RSA PRIVATE KEY-----\n", "boom:\n[redacted]"},
		{"-----BEGIN EC PRIVATE KEY-----\nAAAA\n-----END EC PRIVATE KEY-----", "[redacted]"},
		{"-----BEGIN PRIVATE KEY-----\nBBBB\n-----END PRIVATE KEY-----", "[redacted]"},
		{"-----BEGIN OPENSSH PRIVATE KEY-----\nCCCC\n-----END OPENSSH PRIVATE KEY-----", "[redacted]"},
		{"password=hunter2", "password= [redacted]"},
		{"provisioner secret: s3cr3t-value", "provisioner secret: [redacted]"},
		{"Authorization: Bearer abc.def.ghi", "Authorization: [redacted]"},
		{"api_key=AKIAEXAMPLE", "api_key= [redacted]"},
		{"token=eyJm_fake.jwt", "token= [redacted]"},
		{strings.Repeat("x", 7000), strings.Repeat("x", 2000) + "\u2026 [truncated]"},
		{"", ""},
		{"   ", ""},
		{"  no such file or directory  ", "no such file or directory"},
	}
	for i, tc := range cases {
		if got := Sanitize(tc.input); got != tc.want {
			t.Errorf("case %d: Sanitize = %q, want %q", i, got, tc.want)
		}
	}
	// The null case is covered in TestCSharpGolden. Sanitize's Go signature
	// represents null and empty stderr by the same empty string.
	t.Logf("%d ported sanitizer cases plus null in the differential", len(cases))
}
