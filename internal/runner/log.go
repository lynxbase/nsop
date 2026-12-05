package runner

import (
	"bytes"
	"fmt"
	"os"
	"strings"
	"time"
)

// logger collects log.txt, one "<RFC 3339 time> <source> <message>" line per
// line of a message, and echoes each line to stderr. The source is runner,
// git, build or a package path.
type logger struct {
	buf bytes.Buffer
}

func (l *logger) printf(source, format string, args ...any) {
	now := time.Now().UTC().Format(time.RFC3339)
	for line := range strings.Lines(fmt.Sprintf(format, args...)) {
		line = strings.TrimRight(line, "\r\n")
		if strings.TrimSpace(line) == "" {
			continue
		}
		fmt.Fprintf(&l.buf, "%s %s %s\n", now, source, line)
		fmt.Fprintf(os.Stderr, "%s %s\n", source, line)
	}
}
