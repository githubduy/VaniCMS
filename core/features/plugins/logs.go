// The output of plugins: the last lines each plugin wrote to its standard output or error, kept for the Module Manager.
package plugins

import (
	"bytes"
	"strings"
	"sync"
)

// Sizes of the output kept per plugin: logLines lines are kept, and logShow of them are shown. A line longer than
// logPart bytes is cut there.
const (
	logLines = 50
	logShow  = 20
	logPart  = 4096
)

// logBuf keeps the last lines a plugin wrote.
type logBuf struct {
	mu      sync.Mutex
	partial []byte
	lines   []string
}

// Write splits the output into lines and keeps the last ones.
func (b *logBuf) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.partial = append(b.partial, p...)
	for {
		i := bytes.IndexByte(b.partial, '\n')
		if i < 0 {
			break
		}
		b.add(string(b.partial[:i]))
		b.partial = b.partial[i+1:]
	}
	if len(b.partial) > logPart {
		b.add(string(b.partial))
		b.partial = nil
	}
	return len(p), nil
}

// add keeps one line, and forgets the oldest once there are more than logLines.
func (b *logBuf) add(line string) {
	b.lines = append(b.lines, strings.TrimRight(line, "\r"))
	if len(b.lines) > logLines {
		b.lines = b.lines[len(b.lines)-logLines:]
	}
}

// Tail returns the last lines, at most logShow of them.
func (b *logBuf) Tail() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	lines := b.lines
	if len(lines) > logShow {
		lines = lines[len(lines)-logShow:]
	}
	return append([]string(nil), lines...)
}

// logFor returns the output buffer of a plugin folder, creating it on first use.
func (m *Manager) logFor(id string) *logBuf {
	m.logMu.Lock()
	defer m.logMu.Unlock()
	if m.logs == nil {
		m.logs = map[string]*logBuf{}
	}
	b := m.logs[id]
	if b == nil {
		b = &logBuf{}
		m.logs[id] = b
	}
	return b
}
