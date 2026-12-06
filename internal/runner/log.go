package runner

import (
	"bytes"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"
)

// Logger collects log.txt, one "<RFC 3339 time> <source> <message>" line
// per line of a message, and echoes each line to stderr. The source is
// runner, git, build or a package path in a run, nsop or harness in a
// suite run. It is safe for concurrent use.
type Logger struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *Logger) Printf(source, format string, args ...any) {
	now := time.Now().UTC().Format(time.RFC3339)
	l.mu.Lock()
	defer l.mu.Unlock()
	for line := range strings.Lines(fmt.Sprintf(format, args...)) {
		line = strings.TrimRight(line, "\r\n")
		if strings.TrimSpace(line) == "" {
			continue
		}
		fmt.Fprintf(&l.buf, "%s %s %s\n", now, source, line)
		fmt.Fprintf(os.Stderr, "%s %s\n", source, line)
	}
}

// Bytes returns the log so far.
func (l *Logger) Bytes() []byte {
	l.mu.Lock()
	defer l.mu.Unlock()
	return bytes.Clone(l.buf.Bytes())
}
