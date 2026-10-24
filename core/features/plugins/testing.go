package plugins

// KillForTest kills the current process so tests can check the supervisor restarts it.
func (p *Plugin) KillForTest() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.cmd.Process.Kill()
}

// ProbeWithoutToken calls the plugin socket directly without the core token and returns the status.
func (p *Plugin) ProbeWithoutToken() (int, error) {
	res, err := p.client.Get("http://plugin/_vani/manifest")
	if err != nil {
		return 0, err
	}
	res.Body.Close()
	return res.StatusCode, nil
}
