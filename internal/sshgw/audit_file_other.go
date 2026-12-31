//go:build !unix

package sshgw

import (
	"errors"
	"os"
)

func checkAuditFile(string) error {
	return errors.New("SSHGW_AUDIT_FILE requires Unix file permissions and no-follow opens")
}

func openAuditFile(path string) (*os.File, error) { return nil, checkAuditFile(path) }
