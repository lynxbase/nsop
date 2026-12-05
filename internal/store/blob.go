package store

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"regexp"
)

var sumPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

// blobKey returns blobs/<first two hex chars>/<sum>.
func blobKey(sum string) string {
	return "blobs/" + sum[:2] + "/" + sum
}

// PutBlob stores the content of r and returns its SHA-256 in lower-case hex.
// Storing content that is already present leaves the blob as it is. Blobs
// are source files, so the content is held in memory.
func (s *Store) PutBlob(r io.Reader) (string, error) {
	b, err := io.ReadAll(r)
	if err != nil {
		return "", fmt.Errorf("put blob: %w", err)
	}
	h := sha256.Sum256(b)
	sum := hex.EncodeToString(h[:])
	ctx := context.Background()
	_, err = s.b.Stat(ctx, blobKey(sum))
	if err == nil {
		return sum, nil
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("put blob: %w", err)
	}
	if err := s.b.Put(ctx, blobKey(sum), bytes.NewReader(b)); err != nil {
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
	b, err := readAll(context.Background(), s.b, blobKey(sum))
	if err != nil {
		return nil, fmt.Errorf("read blob: %w", err)
	}
	return b, nil
}
