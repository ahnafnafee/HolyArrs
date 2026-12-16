package plugins

import (
	"os"
	"path/filepath"
)

// funnelFile, in the plugin's data folder, turns on Tailscale Funnel: the
// plugin then lets cloud AI apps reach the AI connection (and only that)
// from the internet (#1604). No file means off.
const funnelFile = "funnel"

// SetFunnel turns Funnel on or off for id and restarts it when running, so
// the change takes effect.
func (e *Engine) SetFunnel(id string, on bool) error {
	if err := e.init(); err != nil {
		return err
	}
	e.opMu.Lock()
	defer e.opMu.Unlock()
	if _, err := e.installed(id); err != nil {
		return err
	}
	dir := e.store.DataDir(id)
	p := filepath.Join(dir, funnelFile)
	if on {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
		tmp := p + ".tmp"
		if err := os.WriteFile(tmp, []byte("on\n"), 0o600); err != nil {
			return err
		}
		if err := os.Rename(tmp, p); err != nil {
			return err
		}
	} else if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
		return err
	}
	e.mu.Lock()
	_, running := e.procs[id]
	e.mu.Unlock()
	if !running {
		return nil
	}
	if err := e.stopProc(id); err != nil {
		return err
	}
	return e.start(id)
}

// FunnelWanted says whether the owner turned Funnel on for id.
func (e *Engine) FunnelWanted(id string) bool {
	b, err := os.ReadFile(filepath.Join(e.store.DataDir(id), funnelFile))
	return err == nil && len(b) >= 2 && string(b[:2]) == "on"
}
