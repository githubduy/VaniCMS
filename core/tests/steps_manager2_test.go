package tests

import (
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"github.com/cucumber/godog"
)

// eventsStillReceived checks that the core still has handled the counted events the number asked for. It waits a moment
// first, so an event that would have been handled twice has time to show.
func (w *world) eventsStillReceived(want int) error {
	if w.events == nil {
		return fmt.Errorf("no event is counted")
	}
	time.Sleep(500 * time.Millisecond)
	if got := w.events.Load(); got != int32(want) {
		return fmt.Errorf("the core handled %d events, want %d", got, want)
	}
	return nil
}

// ownerUninstalls removes a plugin that is switched off, and expects the list to name it as removed.
func (w *world) ownerUninstalls(id string) error {
	if err := w.post(w.client, "/admin/plugins/"+id+"/uninstall", url.Values{}); err != nil {
		return err
	}
	if err := w.status(http.StatusSeeOther); err != nil {
		return err
	}
	if want, loc := "/admin/plugins?removed="+id, w.last.Header.Get("Location"); loc != want {
		return fmt.Errorf("redirected to %q, want %q", loc, want)
	}
	return nil
}

// ownerTriesUninstall sends the removal of a plugin that is on or running, and expects the refusal.
func (w *world) ownerTriesUninstall(id string) error {
	if err := w.post(w.client, "/admin/plugins/"+id+"/uninstall", url.Values{}); err != nil {
		return err
	}
	if err := w.status(http.StatusSeeOther); err != nil {
		return err
	}
	if want, loc := "/admin/plugins?error=plugins.uninstall.first", w.last.Header.Get("Location"); loc != want {
		return fmt.Errorf("redirected to %q, want %q", loc, want)
	}
	return nil
}

// pluginFolderIsGone checks that the folder of a plugin was removed from the plugins folder.
func (w *world) pluginFolderIsGone(id string) error {
	if _, err := os.Stat(filepath.Join(w.plugins, id)); !os.IsNotExist(err) {
		return fmt.Errorf("the folder of %q is still there (%v)", id, err)
	}
	return nil
}

// moduleManagerHasNoRow checks that the Module Manager no longer lists a plugin.
func (w *world) moduleManagerHasNoRow(id string) error {
	if _, err := w.moduleManagerRow(id); err == nil {
		return fmt.Errorf("the Module Manager still lists %q", id)
	}
	return nil
}

func registerManagerMore(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^the core has still received (\d+) events$`, w.eventsStillReceived)
	sc.Step(`^the owner uninstalls the plugin "([^"]*)"$`, w.ownerUninstalls)
	sc.Step(`^the owner tries to uninstall the plugin "([^"]*)"$`, w.ownerTriesUninstall)
	sc.Step(`^the plugin folder "([^"]*)" is gone$`, w.pluginFolderIsGone)
	sc.Step(`^the Module Manager has no row for "([^"]*)"$`, w.moduleManagerHasNoRow)
}
