package main

import (
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"
)

// appLog keeps the last lines the app logged, for Settings, Advanced, Show app logs.
var appLog = &logBuffer{}

const maxLogLines = 500

type logBuffer struct {
	mu    sync.Mutex
	lines []string
}

// logf adds a line to the app log, and to the standard error output.
func logf(format string, args ...any) {
	line := time.Now().Format("15:04:05") + " " + fmt.Sprintf(format, args...)
	appLog.mu.Lock()
	appLog.lines = append(appLog.lines, line)
	if len(appLog.lines) > maxLogLines {
		appLog.lines = appLog.lines[len(appLog.lines)-maxLogLines:]
	}
	appLog.mu.Unlock()
	_, _ = io.WriteString(os.Stderr, line+"\n")
}

func (b *logBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.lines) == 0 {
		return "The log is empty."
	}
	return strings.Join(b.lines, "\n")
}
