package qbittorrent

// qBittorrent 5.0 renamed "paused" to "stopped" (WebAPI 2.11.0). The 4.x
// names are mapped to the 5.x ones so callers compare one set of states.
var legacyStates = map[string]string{
	"pausedUP": "stoppedUP",
	"pausedDL": "stoppedDL",
	"paused":   "stopped",
}

// NormalizeState returns the qBittorrent 5 name for a torrent state: the
// 4.x names pausedUP, pausedDL and paused become stoppedUP, stoppedDL and
// stopped. Every other state is returned unchanged. Torrents applies it to
// every torrent it returns.
func NormalizeState(state string) string {
	if v, ok := legacyStates[state]; ok {
		return v
	}
	return state
}
