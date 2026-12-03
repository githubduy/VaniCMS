package plugins

import (
	"errors"
	"os"
	"path/filepath"
)

// errUninstallFirst is why a plugin cannot be removed yet: it is still on, or still running. The owner switches it off
// and restarts VaniCMS first, so the program is not in use.
var errUninstallFirst = errors.New("plugins.uninstall.first")

// Uninstall removes a plugin folder and its row in the plugin table. The plugin must be switched off and must not be
// running. Its data stays in the database, as it does for a switched-off plugin.
func (m *Manager) Uninstall(id string) error {
	if !installIDRe.MatchString(id) {
		return errors.New("plugins.uninstall.badid")
	}
	if m.running(id) != nil || m.enabled(id) {
		return errUninstallFirst
	}
	if err := os.RemoveAll(filepath.Join(m.Dir, id)); err != nil {
		return err
	}
	_, err := m.DB.Exec(`DELETE FROM plugins WHERE id = ?`, id)
	return err
}
