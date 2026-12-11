package multisource

// loadTokenFile restores persisted account credentials while protecting the
// resolver's token fields from concurrent playback requests.
func (r *NativeQobuzResolver) loadTokenFile() {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.loadTokenFileLocked()
}
