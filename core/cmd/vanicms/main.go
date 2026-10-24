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

	"github.com/vanicms/vanicms/core/app/httpapi"
	"github.com/vanicms/vanicms/core/migrations"
	"github.com/vanicms/vanicms/core/shared/browser"
	"github.com/vanicms/vanicms/core/shared/config"
	"github.com/vanicms/vanicms/core/shared/sqlitex"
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
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		dataDir = filepath.Join(filepath.Dir(exe), "data")
	}
	if err := os.MkdirAll(filepath.Join(dataDir, "uploads"), 0o755); err != nil {
		return err
	}
	cfg, err := config.Load(dataDir)
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}
	db, err := sqlitex.Open(filepath.Join(dataDir, "site.db"))
	if err != nil {
		return fmt.Errorf("db: %w", err)
	}
	defer db.Close()
	if _, err := sqlitex.Migrate(db, "core", migrations.FS, "."); err != nil {
		return err
	}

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
		Handler:           (&httpapi.Server{DB: db, Version: version}).Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	if openBrowser {
		_ = browser.Open(url)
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
