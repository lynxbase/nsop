package store

import (
	"context"
	"io"
	"regexp"
)

// Backend holds the files of a store as objects named by slash-separated
// keys relative to the store's root, such as "runs/<id>/run.json". A local
// directory and an S3 bucket implement it. Implementations are safe for
// concurrent use.
type Backend interface {
	// Get opens object key. A missing object returns an error matching
	// fs.ErrNotExist.
	Get(ctx context.Context, key string) (io.ReadCloser, error)
	// Stat returns the size and version of object key. A missing object
	// returns an error matching fs.ErrNotExist.
	Stat(ctx context.Context, key string) (Info, error)
	// Put writes object key from r. A reader sees the previous content or
	// all of the new content, never a part of it.
	Put(ctx context.Context, key string, r io.Reader) error
	// Delete removes object key. A missing object is not an error.
	Delete(ctx context.Context, key string) error
	// List calls fn for every object whose key starts with prefix, in no
	// particular order. With delimited set, an object that has a "/" in
	// its key after prefix is reported only through the key up to and
	// including that "/", once, as an entry with Dir set.
	List(ctx context.Context, prefix string, delimited bool, fn func(Entry) error) error
	// String names the location for logs. It never holds a secret.
	String() string
}

// Info describes an object.
type Info struct {
	Size int64
	// Version changes whenever the content does: the ETag of an object,
	// the size and modification time of a file.
	Version string
	// MD5 is the hex MD5 digest of the content when the backend knows it
	// without reading the object, else empty.
	MD5 string
}

// Entry is an object or, from a delimited listing, a common prefix.
type Entry struct {
	Key  string
	Dir  bool // Key is a common prefix ending in "/"; Info is zero
	Info Info
}

var md5Pattern = regexp.MustCompile(`^[0-9a-f]{32}$`)

// readAll reads object key of b.
func readAll(ctx context.Context, b Backend, key string) ([]byte, error) {
	r, err := b.Get(ctx, key)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return io.ReadAll(r)
}
