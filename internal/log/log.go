package log

import (
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Append writes a timestamped line to the evolution log file.
func Append(logPath, level, msg string) {
	if logPath == "" {
		return
	}
	if err := os.MkdirAll(filepath.Dir(logPath), 0o755); err != nil {
		fmt.Fprintf(os.Stderr, "evolution: log dir: %v\n", err)
		return
	}
	f, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		fmt.Fprintf(os.Stderr, "evolution: log open: %v\n", err)
		return
	}
	defer f.Close()
	ts := time.Now().UTC().Format(time.RFC3339)
	fmt.Fprintf(f, "%s [%s] %s\n", ts, level, msg)
}
