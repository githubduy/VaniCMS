// Dependencies between plugins. A plugin lists the plugins it needs; it runs only when each of them runs too, so a
// plugin whose needs are missing, switched off or failed waits instead of running half-working.

package plugins

// resolve splits the started plugins into those that run and those that wait. For each waiting plugin it gives the
// plugins it needs that do not run.
func resolve(found []*Plugin) ([]*Plugin, map[string][]string) {
	ready := map[string]bool{}
	for changed := true; changed; {
		changed = false
		for _, p := range found {
			mf := p.manifest()
			if !ready[mf.ID] && len(unmet(mf.Requires, ready)) == 0 {
				ready[mf.ID], changed = true, true
			}
		}
	}
	var run []*Plugin
	waiting := map[string][]string{}
	for _, p := range found {
		mf := p.manifest()
		if ready[mf.ID] {
			run = append(run, p)
		} else {
			waiting[mf.ID] = unmet(mf.Requires, ready)
		}
	}
	return run, waiting
}

// unmet returns the ids that are not ready.
func unmet(ids []string, ready map[string]bool) []string {
	var out []string
	for _, id := range ids {
		if !ready[id] {
			out = append(out, id)
		}
	}
	return out
}

// Waiting returns the plugins that are on but do not start, with the plugins they need that do not run.
func (m *Manager) Waiting() map[string][]string { return m.waiting }
