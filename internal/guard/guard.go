package guard

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

const (
	// EnvSuppressHooks tells hook handlers to no-op (set on evolution subprocesses).
	EnvSuppressHooks = "EVOLUTION_SUPPRESS_HOOKS"
	lockFileName     = ".evolution.lock"
)

// ErrBusy indicates an evolution operation is already in progress.
var ErrBusy = errors.New("evolution operation already in progress")

// ShouldSkipHooks reports whether hook handlers must not ingest or trigger reflect.
func ShouldSkipHooks() bool {
	return os.Getenv(EnvSuppressHooks) == "1"
}

// EnvironWithSuppress returns env with EVOLUTION_SUPPRESS_HOOKS=1 for child processes.
func EnvironWithSuppress(base []string) []string {
	return setEnv(base, EnvSuppressHooks, "1")
}

// LockPath returns the evolution lock file path.
func LockPath(evolutionDir string) string {
	return filepath.Join(evolutionDir, lockFileName)
}

// IsLocked reports whether an evolution lock is held by a live process.
func IsLocked(evolutionDir string) bool {
	path := LockPath(evolutionDir)
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil {
		return false
	}
	return processAlive(pid)
}

// Acquire creates the evolution lock file. Caller must invoke release when done.
func Acquire(evolutionDir string) (release func(), err error) {
	if err := os.MkdirAll(evolutionDir, 0o755); err != nil {
		return nil, err
	}
	path := LockPath(evolutionDir)
	if err := writeLock(path); err != nil {
		if errors.Is(err, ErrBusy) && isStaleLock(path) {
			_ = os.Remove(path)
			if err = writeLock(path); err != nil {
				return nil, err
			}
		} else {
			return nil, err
		}
	}
	return func() { _ = os.Remove(path) }, nil
}

func writeLock(path string) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		if os.IsExist(err) {
			return ErrBusy
		}
		return err
	}
	defer f.Close()
	_, err = fmt.Fprintf(f, "%d\n", os.Getpid())
	return err
}

func isStaleLock(path string) bool {
	data, err := os.ReadFile(path)
	if err != nil {
		return true
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil {
		return true
	}
	return !processAlive(pid)
}

func processAlive(pid int) bool {
	proc, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	return proc.Signal(syscall.Signal(0)) == nil
}

func setEnv(base []string, key, value string) []string {
	prefix := key + "="
	out := make([]string, 0, len(base)+1)
	replaced := false
	for _, entry := range base {
		if strings.HasPrefix(entry, prefix) {
			out = append(out, prefix+value)
			replaced = true
			continue
		}
		out = append(out, entry)
	}
	if !replaced {
		out = append(out, prefix+value)
	}
	return out
}
