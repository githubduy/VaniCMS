package plugins

import "path/filepath"

// Status is what the Module Manager shows for one plugin folder.
type Status struct {
	ID      string
	Version string
	On      bool     // the switch: a plugin that is on starts at the next start
	Running bool     // the plugin is serving requests now
	Needs   []string // plugins it needs that do not run, so it waits
	Hooks   []string // hooks it listens to while it runs
}

// enabled reads the switch of a plugin. A plugin without a row is on; the row is created so the admin lists it.
func (m *Manager) enabled(id string) bool {
	if _, err := m.DB.Exec(`INSERT OR IGNORE INTO plugins (id) VALUES (?)`, id); err != nil {
		return true
	}
	var on int
	if err := m.DB.QueryRow(`SELECT enabled FROM plugins WHERE id = ?`, id).Scan(&on); err != nil {
		return true
	}
	return on == 1
}

// Statuses lists every plugin folder with its switch, and whether it runs now.
func (m *Manager) Statuses() []Status {
	var out []Status
	for _, exe := range m.Discover() {
		id := filepath.Base(filepath.Dir(exe))
		st := Status{ID: id, On: m.enabled(id), Needs: m.waiting[id]}
		_ = m.DB.QueryRow(`SELECT version FROM plugins WHERE id = ?`, id).Scan(&st.Version)
		for _, p := range m.list {
			if mf := p.manifest(); mf.ID == id && p.Up() {
				st.Running, st.Version, st.Hooks = true, mf.Version, mf.Hooks
			}
		}
		out = append(out, st)
	}
	return out
}
