// Package plugins is the Module Manager: finds plugin executables, starts them as child processes,
// supervises them and proxies their routes. Files: manager.go (lifecycle), proxy.go (HTTP mount).
package plugins

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"github.com/vanicms/vanicms/core/shared/hooks"
	"github.com/vanicms/vanicms/core/shared/sqlitex"
	"github.com/vanicms/vanicms/sdk"
)

// Plugin is one running (or failed) plugin process.
type Plugin struct {
	Manifest sdk.Manifest
	exe      string
	sock     string
	token    string
	client   *http.Client
	callback string       // unix socket where the plugin sends its events
	cbSrv    *http.Server // serves callback
	jobs     chan hookJob // actions waiting for this plugin; work delivers them in order

	mu     sync.Mutex
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	exited chan struct{} // closed when the current process has exited
	up     bool
	fails  int
}

// Up reports whether the process is currently serving.
func (p *Plugin) Up() bool { p.mu.Lock(); defer p.mu.Unlock(); return p.up }

// manifest returns the manifest the plugin announced at its handshake.
func (p *Plugin) manifest() sdk.Manifest {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.Manifest
}

// Manager owns all plugin processes.
type Manager struct {
	Dir    string // folder with one sub-folder per plugin: plugins/<id>/vani-<id>.exe
	DBPath string
	DB     *sql.DB
	// UserOf returns the authenticated user of a request; passed to plugins as headers.
	UserOf func(*http.Request) (int64, string)
	// Locale returns the language of a request; plugins receive it in sdk.HeaderLocale.
	Locale func(*http.Request) string
	// Format returns how the site writes dates and numbers for a request; plugins get it in the sdk.HeaderDate headers.
	Format func(*http.Request) sdk.Format
	// Render wraps plugin page envelopes in the active theme.
	Render Renderer
	// ThemeDir returns the folder of the active theme when that theme may replace plugin templates, or "".
	ThemeDir func(*http.Request) string
	// Bus receives the events plugins emit. Nil drops them.
	Bus  *hooks.Bus
	ctx  context.Context
	stop context.CancelFunc
	list []*Plugin

	// waiting lists the plugins that are on but do not start, with the plugins they need that do not run.
	waiting map[string][]string
}

// MaxFails is how many crashes in a row disable a plugin.
const MaxFails = 5

// Discover returns plugin executables: <Dir>/<id>/vani-<id>(.exe).
func (m *Manager) Discover() []string {
	dirs, _ := os.ReadDir(m.Dir)
	var out []string
	for _, d := range dirs {
		if !d.IsDir() {
			continue
		}
		exe := filepath.Join(m.Dir, d.Name(), "vani-"+d.Name()+exeSuffix())
		if _, err := os.Stat(exe); err == nil {
			out = append(out, exe)
		}
	}
	return out
}

// StartAll launches every discovered plugin and waits for its handshake. A plugin runs only when the plugins it needs
// run too; the others are stopped and listed by Waiting.
func (m *Manager) StartAll() error {
	m.ctx, m.stop = context.WithCancel(context.Background())
	var found []*Plugin
	for _, exe := range m.Discover() {
		id := filepath.Base(filepath.Dir(exe))
		if !m.enabled(id) { // switched off in the Module Manager: not started, data kept
			continue
		}
		p := &Plugin{exe: exe, token: randomHex(24), sock: filepath.Join(os.TempDir(), "vani-"+randomHex(6)+".sock"), callback: filepath.Join(os.TempDir(), "vani-"+randomHex(6)+".sock"), jobs: make(chan hookJob, queueSize)}
		if err := m.listenEvents(p); err != nil {
			return fmt.Errorf("plugin %s: %w", filepath.Base(exe), err)
		}
		p.client = &http.Client{Timeout: 30 * time.Second, Transport: &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, "unix", p.sock)
			},
		}}
		if err := m.launch(p); err != nil {
			return fmt.Errorf("plugin %s: %w", filepath.Base(exe), err)
		}
		if err := m.handshake(p); err != nil {
			m.kill(p)
			return fmt.Errorf("plugin %s: %w", filepath.Base(exe), err)
		}
		found = append(found, p)
	}
	run, waiting := resolve(found)
	m.waiting = waiting
	for _, p := range found {
		if needs, ok := waiting[p.manifest().ID]; ok {
			log.Printf("plugin %s waits for %v", p.manifest().ID, needs)
			m.kill(p)
		}
	}
	for i, p := range run {
		mf := p.manifest()
		if _, err := sqlitex.MigrateMap(m.DB, mf.ID, mf.Migrations); err != nil {
			for _, q := range run[i:] {
				m.kill(q)
			}
			return err
		}
		_, _ = m.DB.Exec(`UPDATE plugins SET version = ? WHERE id = ?`, mf.Version, filepath.Base(filepath.Dir(p.exe)))
		m.list = append(m.list, p)
		go m.supervise(p)
		go m.work(p)
	}
	return nil
}

// Plugins returns the started plugins.
func (m *Manager) Plugins() []*Plugin { return m.list }

// StopAll closes every plugin's stdin (they exit) and kills stragglers.
func (m *Manager) StopAll() {
	if m.stop != nil {
		m.stop()
	}
	for _, p := range m.list {
		m.kill(p)
	}
}

func (m *Manager) launch(p *Plugin) error {
	cmd := exec.Command(p.exe)
	cmd.Env = append(os.Environ(), sdk.EnvSocket+"="+p.sock, sdk.EnvToken+"="+p.token, sdk.EnvDB+"="+m.DBPath, sdk.EnvCallback+"="+p.callback)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	p.mu.Lock()
	p.cmd, p.stdin, p.exited = cmd, stdin, make(chan struct{})
	p.mu.Unlock()
	return nil
}

// handshake polls the manifest endpoint until the plugin answers (max 5 s).
func (m *Manager) handshake(p *Plugin) error {
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		req, _ := http.NewRequest("GET", "http://plugin/_vani/manifest", nil)
		req.Header.Set(sdk.HeaderToken, p.token)
		res, err := p.client.Do(req)
		if err == nil {
			var mf sdk.Manifest
			err = json.NewDecoder(res.Body).Decode(&mf)
			res.Body.Close()
			if err != nil {
				return err
			}
			if mf.Protocol != sdk.ProtocolVersion {
				return fmt.Errorf("protocol %d not supported (core speaks %d)", mf.Protocol, sdk.ProtocolVersion)
			}
			p.mu.Lock()
			p.Manifest, p.up = mf, true
			p.mu.Unlock()
			return nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	return fmt.Errorf("no handshake within 5s")
}

// supervise restarts a crashed plugin with backoff; gives up after MaxFails crashes in a row.
func (m *Manager) supervise(p *Plugin) {
	for {
		p.mu.Lock()
		cmd, exited := p.cmd, p.exited
		p.mu.Unlock()
		_ = cmd.Wait()
		close(exited)
		p.mu.Lock()
		p.up = false
		p.fails++
		fails := p.fails
		p.mu.Unlock()
		if m.ctx.Err() != nil {
			return
		}
		if fails >= MaxFails {
			log.Printf("plugin %s crashed %d times, disabled", p.manifest().ID, fails)
			return
		}
		time.Sleep(time.Duration(fails*fails) * 100 * time.Millisecond)
		if err := m.launch(p); err != nil {
			log.Printf("plugin %s restart: %v", p.manifest().ID, err)
			return
		}
		if err := m.handshake(p); err == nil {
			p.mu.Lock()
			p.fails = 0
			p.mu.Unlock()
		}
	}
}

func (m *Manager) kill(p *Plugin) {
	p.mu.Lock()
	cmd, stdin, exited := p.cmd, p.stdin, p.exited
	p.mu.Unlock()
	if stdin != nil {
		_ = stdin.Close()
	}
	if cmd != nil && cmd.Process != nil {
		select {
		case <-exited:
		case <-time.After(2 * time.Second):
			_ = cmd.Process.Kill()
		}
	}
	_ = os.Remove(p.sock)
	p.stopEvents()
}

func exeSuffix() string {
	if runtime.GOOS == "windows" {
		return ".exe"
	}
	return ""
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
