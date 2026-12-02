package everything

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Entry is one file or folder result.
type Entry struct {
	Path string
	Dir  bool
}

// ErrNotRunning means the WinBox Everything instance is not answering. The
// launcher shows its hint instead of an error.
var ErrNotRunning = errors.New("everything is not running")

// ExitMissing is the ES exit code when no Everything instance answers.
const ExitMissing = 8

func (m *Manager) command(ctx context.Context, args ...string) ([]byte, error) {
	program := m.ESPath()
	if _, err := os.Stat(program); err != nil {
		return nil, ErrNotRunning
	}
	cmd := exec.CommandContext(ctx, program, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: hiddenWindow}
	cmd.WaitDelay = 200 * time.Millisecond
	output, err := cmd.Output()
	if err == nil {
		return output, nil
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == ExitMissing {
		return nil, ErrNotRunning
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	message := strings.TrimSpace(string(output))
	if message == "" && errors.As(err, &exit) {
		message = strings.TrimSpace(string(exit.Stderr))
	}
	if message == "" {
		return nil, err
	}
	return nil, fmt.Errorf("%s", message)
}

// Search finds local files and folders matching text. limit below one means
// the caller only wants the health check.
func (m *Manager) Search(ctx context.Context, text string, limit int, syntax bool) ([]Entry, error) {
	terms := QueryTerms(text, syntax)
	if len(terms) == 0 {
		return nil, nil
	}
	// Each term travels as its own argument after "--", so ES never reads
	// quotes or a leading dash as syntax. A quoted argument would become an
	// exact phrase in Everything and silently match nothing.
	args := []string{"-instance", Instance, "-cp", "65001", "-n", strconv.Itoa(limit), "--"}
	args = append(args, terms...)
	output, err := m.command(ctx, args...)
	if err != nil {
		return nil, err
	}
	var entries []Entry
	for _, line := range strings.Split(string(output), "\n") {
		path := strings.TrimRight(line, "\r")
		if path == "" {
			continue
		}
		if info, statErr := os.Stat(path); statErr == nil {
			entries = append(entries, Entry{Path: path, Dir: info.IsDir()})
		} else {
			entries = append(entries, Entry{Path: path})
		}
		if len(entries) == limit {
			break
		}
	}
	return entries, nil
}

// Version reports the version of the running instance, which proves the
// instance answers and gives the settings page something to show.
func (m *Manager) Version(ctx context.Context) (string, error) {
	output, err := m.command(ctx, "-instance", Instance, "-get-everything-version")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(output)), nil
}

// Count reports how many items the running instance has indexed.
func (m *Manager) Count(ctx context.Context) (int, error) {
	output, err := m.command(ctx, "-instance", Instance, "-get-result-count", "")
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(strings.TrimSpace(string(output)))
}

// QueryTerms prepares the typed text for the ES search as separate terms, so
// the command line needs no quoting. Unless the user enabled Everything syntax,
// operators are searched literally.
func QueryTerms(text string, syntax bool) []string {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	if !syntax {
		text = strings.Map(func(r rune) rune {
			switch r {
			case '"', '|', '<', '>', '!', '^', '*', '?', '(', ')' :
				return ' '
			}
			return r
		}, text)
	}
	var terms []string
	for _, term := range strings.Fields(text) {
		// A term that starts with a dash is either an option or an exclusion
		// in Everything's own syntax; a literal search drops that prefix so
		// the word still finds its files.
		if !syntax {
			term = strings.TrimLeft(term, "-")
		}
		if term != "" {
			terms = append(terms, term)
		}
	}
	return terms
}
