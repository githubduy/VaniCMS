package tests

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

// Folders of the sample plugins the tests start. Each holds one folder per plugin, with the plugin inside as vani-<id>.
// The shop plugin is in both, because setup can only finish when a site type is offered by a running plugin.
var (
	fixtureDir string // the shop plugin, the hook plugin and the companion plugin, which needs the hook plugin
	aloneDir   string // the shop plugin and the companion plugin, without the hook plugin
)

// buildFixtures compiles the sample plugins into their folders under dir.
func buildFixtures(dir string) {
	const shop = "github.com/vanicms/vanicms/plugins/shop/cmd/vani-shop"
	const companion = "github.com/vanicms/vanicms/core/tests/fixtures/companion"
	fixtureDir = filepath.Join(dir, "fixtures")
	aloneDir = filepath.Join(dir, "alone")
	buildPlugin(filepath.Join(fixtureDir, "shop", "vani-shop"), shop)
	buildPlugin(filepath.Join(fixtureDir, "hooktest", "vani-hooktest"), "github.com/vanicms/vanicms/core/tests/fixtures/hooktest")
	buildPlugin(filepath.Join(fixtureDir, "companion", "vani-companion"), companion)
	buildPlugin(filepath.Join(fixtureDir, "badproto", "vani-badproto"), "github.com/vanicms/vanicms/core/tests/fixtures/badproto")
	buildPlugin(filepath.Join(aloneDir, "shop", "vani-shop"), shop)
	buildPlugin(filepath.Join(aloneDir, "companion", "vani-companion"), companion)
}

// buildPlugin compiles one plugin package into out, with the .exe suffix on Windows.
func buildPlugin(out, pkg string) {
	if runtime.GOOS == "windows" {
		out += ".exe"
	}
	cmd := exec.Command("go", "build", "-o", out, pkg)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		panic("build " + pkg + ": " + err.Error())
	}
}
