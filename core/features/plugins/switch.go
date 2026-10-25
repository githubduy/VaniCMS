package plugins

import "path/filepath"

// Status is what the Module Manager shows for one plugin folder.
type Status struct {
	ID      string
	Name    string // the name the plugin announced; the folder id until it has run
	Version string
	On      bool     // the switch: a plugin that is on starts at the next start
	State   string   // translation key of what the plugin does now
	Needs   []string // plugins it needs that do not serve now
	Hooks   []string // hooks it listens to while it runs
	Error   string   // why it does not run, when it failed
	Log     []string // the last lines the plugin wrote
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

// Statuses lists every plugin folder with its switch and what it does now. The state is worked out at each call.
func (m *Manager) Statuses() []Status {
	live := m.live()
	var out []Status
	for _, exe := range m.Discover() {
		id := filepath.Base(filepath.Dir(exe))
		st := Status{ID: id, Name: id, On: m.enabled(id), Log: m.logFor(id).Tail()}
		_ = m.DB.QueryRow(`SELECT version, name FROM plugins WHERE id = ?`, id).Scan(&st.Version, &st.Name)
		if st.Name == "" {
			st.Name = id
		}
		p := m.running(id)
		needs, waiting := m.waiting[id]
		switch {
		case !st.On && p != nil:
			st.State = "plugins.pending_stop"
		case !st.On:
			st.State = "plugins.off"
		case m.failed[id] != "":
			st.State, st.Error = "plugins.failed", m.failed[id]
		case p == nil && waiting:
			st.State, st.Needs = "plugins.waiting", needs
		case p == nil:
			st.State = "plugins.pending_start"
		case p.failureText() != "":
			st.State, st.Error = "plugins.failed", p.failureText()
		case !p.Up():
			st.State = "plugins.restarting"
		default:
			mf := p.manifest()
			if mf.Name != "" {
				st.Name = mf.Name
			}
			st.Version, st.Hooks = mf.Version, mf.Hooks
			st.Needs = unmet(mf.Requires, live)
			st.State = "plugins.running"
			if len(st.Needs) > 0 {
				st.State = "plugins.waiting"
			}
		}
		out = append(out, st)
	}
	return out
}
