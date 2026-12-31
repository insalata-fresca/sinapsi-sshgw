//go:build unix

package sshgw

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/sys/unix"
)

var (
	errAuditDir  = errors.New("SSHGW_AUDIT_FILE: require an existing writable directory without symlinks")
	errAuditFile = errors.New("SSHGW_AUDIT_FILE: require a writable regular file with mode 0600 and no symlinks")
)

// Walk the directory one component at a time. Keep the final directory
// pinned for both openat and fsync, even if a name changes underneath us.
func auditDir(path string) (*os.File, error) {
	if !filepath.IsAbs(path) || path == "/" || filepath.Clean(path) != path ||
		!utf8.ValidString(path) || strings.ContainsFunc(path, unicode.IsControl) {
		return nil, errors.New("SSHGW_AUDIT_FILE: expected a clean absolute file path without control characters")
	}
	const flags = unix.O_DIRECTORY | unix.O_RDONLY | unix.O_NOFOLLOW | unix.O_CLOEXEC
	fd, err := unix.Open("/", flags, 0)
	if err != nil {
		return nil, errAuditDir
	}
	parent := filepath.Dir(path)
	for _, part := range strings.Split(parent, "/") {
		if part == "" {
			continue
		}
		next, err := unix.Openat(fd, part, flags, 0)
		unix.Close(fd)
		if err != nil {
			return nil, errAuditDir
		}
		fd = next
	}
	dir := os.NewFile(uintptr(fd), parent)
	info, err := dir.Stat()
	if err != nil || info.Mode().Perm()&0222 == 0 || info.Mode().Perm()&0111 == 0 ||
		unix.Faccessat(fd, ".", unix.W_OK|unix.X_OK, 0) != nil {
		dir.Close()
		return nil, errAuditDir
	}
	return dir, nil
}

const auditOpenFlags = unix.O_NOFOLLOW | unix.O_NONBLOCK | unix.O_CLOEXEC | unix.O_NOCTTY

// Offline checks only read the last byte of a nonempty private regular file.
func checkAuditFile(path string) error {
	dir, err := auditDir(path)
	if err != nil {
		return err
	}
	defer dir.Close()
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil || !privateFile(info) || unix.Access(path, unix.W_OK) != nil {
		return errAuditFile
	}
	return checkAuditTail(dir, path, info)
}

// Never join a new intent to a torn last line after a crash. Read through
// the pinned directory and verify the descriptor before reading any bytes.
func checkAuditTail(dir *os.File, path string, info os.FileInfo) error {
	if info.Size() == 0 {
		return nil
	}
	fd, err := unix.Openat(int(dir.Fd()), filepath.Base(path), auditOpenFlags|unix.O_RDONLY, 0)
	if err != nil {
		return errAuditFile
	}
	reader := os.NewFile(uintptr(fd), path)
	defer reader.Close()
	other, err := reader.Stat()
	if err != nil || !privateFile(other) || !os.SameFile(info, other) {
		return errAuditFile
	}
	var last [1]byte
	if _, err := reader.ReadAt(last[:], other.Size()-1); err != nil {
		return errAuditFile
	}
	if last[0] != '\n' {
		return errors.New("SSHGW_AUDIT_FILE: incomplete last record")
	}
	return nil
}

func openAuditFile(path string) (*os.File, error) {
	dir, err := auditDir(path)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	name := filepath.Base(path)
	fd, err := unix.Openat(int(dir.Fd()), name, auditOpenFlags|unix.O_CREAT|unix.O_WRONLY|unix.O_APPEND, 0600)
	if err != nil {
		return nil, errAuditFile
	}
	file := os.NewFile(uintptr(fd), path)
	info, err := file.Stat()
	// Sync once on open, including after a previous interrupted creation.
	if err != nil || !privateFile(info) || dir.Sync() != nil {
		file.Close()
		return nil, errAuditFile
	}
	if err := checkAuditTail(dir, path, info); err != nil {
		file.Close()
		return nil, err
	}
	return file, nil
}
