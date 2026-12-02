// Command vanicms is the VaniCMS core: one binary, data/ next to it, opens the browser on start.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/vanicms/vanicms/core/app"
	"github.com/vanicms/vanicms/core/shared/browser"
)

var version = "dev"

func main() {
	dataFlag := flag.String("data", "", "data folder (default: data/ next to the executable)")
	portFlag := flag.Int("port", 0, "port (default: config.json, then 8080, then a free one)")
	noBrowser := flag.Bool("no-browser", false, "do not open the browser")
	restarted := flag.Bool("restarted", false, "started by a restart from the Module Manager: wait for the port")
	flag.Parse()

	if err := run(*dataFlag, *portFlag, !*noBrowser, *restarted); err != nil {
		log.Fatal(err)
	}
}

func run(dataDir string, port int, openBrowser, restarted bool) error {
	if dataDir == "" {
		dataDir = filepath.Join(filepath.Dir(exePath()), "data")
	}
	a, err := app.New(dataDir, filepath.Join(filepath.Dir(exePath()), "plugins"), version)
	if err != nil {
		return err
	}
	defer a.Close()
	cfg := a.Config

	// A hosting platform sets PORT: listen on all interfaces at that port, fail rather than pick another port,
	// and do not open a browser. Without PORT the site stays on localhost, as on a desktop.
	host, strict := "127.0.0.1", false
	if port == 0 {
		if env := os.Getenv("PORT"); env != "" {
			p, err := strconv.Atoi(env)
			if err != nil || p < 1 || p > 65535 {
				return fmt.Errorf("PORT must be a port number between 1 and 65535, got %q", env)
			}
			port, host, strict, openBrowser = p, "0.0.0.0", true, false
		} else {
			port = cfg.Port
		}
	}
	ln, err := listen(host, port, restarted, strict)
	if err != nil {
		return err
	}
	url := "http://" + ln.Addr().String()
	fmt.Println("VaniCMS", version, "running at", url)
	fmt.Println("Data folder:", dataDir)

	srv := &http.Server{
		Handler:           a.Handler,
		ReadHeaderTimeout: 10 * time.Second,
	}
	if openBrowser {
		_ = browser.Open(url + a.StartPath())
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	var restarting atomic.Bool
	go func() {
		select {
		case <-ctx.Done():
		case <-a.Restart:
			restarting.Store(true)
		}
		sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(sctx)
	}()
	if err := srv.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	a.Close()
	if restarting.Load() {
		return relaunch()
	}
	return nil
}

// relaunch starts a new copy of this program with the same arguments, without a browser, and asks it to wait for the
// port. The old copy has closed the site and the port before it calls this.
func relaunch() error {
	var args []string
	for _, arg := range os.Args[1:] {
		if arg == "-no-browser" || arg == "--no-browser" || arg == "-restarted" || arg == "--restarted" {
			continue
		}
		args = append(args, arg)
	}
	args = append(args, "-no-browser", "-restarted")
	cmd := exec.Command(exePath(), args...)
	detach(cmd)
	return cmd.Start()
}

// listen tries the wanted port on host, falling back to any free localhost port unless strict. A restarted copy waits
// for the wanted port, because the copy before it is still closing.
func listen(host string, port int, restarted, strict bool) (net.Listener, error) {
	addr := fmt.Sprintf("%s:%d", host, port)
	if restarted {
		deadline := time.Now().Add(20 * time.Second)
		for {
			ln, err := net.Listen("tcp", addr)
			if err == nil || time.Now().After(deadline) {
				return ln, err
			}
			time.Sleep(200 * time.Millisecond)
		}
	}
	ln, err := net.Listen("tcp", addr)
	if err == nil || strict {
		return ln, err
	}
	return net.Listen("tcp", "127.0.0.1:0")
}

func exePath() string {
	exe, err := os.Executable()
	if err != nil {
		return "."
	}
	return exe
}
