package store

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
)

var sumPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

// blobPath returns blobs/<first two hex chars>/<sum>.
func (s *Store) blobPath(sum string) string {
	return filepath.Join(s.dir, "blobs", sum[:2], sum)
}

// PutBlob stores the content of r and returns its SHA-256 in lower-case hex.
// Storing content that is already present leaves the blob as it is.
func (s *Store) PutBlob(r io.Reader) (string, error) {
	tmp, err := os.CreateTemp(filepath.Join(s.dir, "blobs"), ".tmp-*")
	if err != nil {
		return "", fmt.Errorf("put blob: %w", err)
	}
	defer os.Remove(tmp.Name())
	h := sha256.New()
	_, err = io.Copy(io.MultiWriter(tmp, h), r)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return "", fmt.Errorf("put blob: %w", err)
	}
	sum := hex.EncodeToString(h.Sum(nil))
	dst := s.blobPath(sum)
	if _, err := os.Stat(dst); err == nil {
		return sum, nil
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return "", fmt.Errorf("put blob: %w", err)
	}
	if err := os.Rename(tmp.Name(), dst); err != nil {
		return "", fmt.Errorf("put blob: %w", err)
	}
	return sum, nil
}

// Blob returns the content of the blob with SHA-256 sum in lower-case hex.
// A missing blob returns an error matching fs.ErrNotExist.
func (s *Store) Blob(sum string) ([]byte, error) {
	if !sumPattern.MatchString(sum) {
		return nil, fmt.Errorf("read blob %q: not a SHA-256 hex digest", sum)
	}
	b, err := os.ReadFile(s.blobPath(sum))
	if err != nil {
		return nil, fmt.Errorf("read blob: %w", err)
	}
	return b, nil
}
