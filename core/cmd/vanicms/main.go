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
	"os/signal"
	"path/filepath"
	"time"

	"github.com/vanicms/vanicms/core/app"
	"github.com/vanicms/vanicms/core/shared/browser"
)

var version = "dev"

func main() {
	dataFlag := flag.String("data", "", "data folder (default: data/ next to the executable)")
	portFlag := flag.Int("port", 0, "port (default: config.json, then 8080, then a free one)")
	noBrowser := flag.Bool("no-browser", false, "do not open the browser")
	flag.Parse()

	if err := run(*dataFlag, *portFlag, !*noBrowser); err != nil {
		log.Fatal(err)
	}
}

func run(dataDir string, port int, openBrowser bool) error {
	if dataDir == "" {
		dataDir = filepath.Join(filepath.Dir(exePath()), "data")
	}
	a, err := app.New(dataDir, filepath.Join(filepath.Dir(exePath()), "plugins"), version)
	if err != nil {
		return err
	}
	defer a.Close()
	cfg := a.Config

	if port == 0 {
		port = cfg.Port
	}
	ln, err := listen(port)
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
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(sctx)
	}()
	if err := srv.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// listen tries the wanted port on localhost, falling back to any free port.
func listen(port int) (net.Listener, error) {
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err == nil {
		return ln, nil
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
