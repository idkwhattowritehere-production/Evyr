package media

import "time"

// State is a snapshot of playback state for system media integration.
type State struct {
	Playing  bool
	Paused   bool
	Title    string
	Artist   string
	Album    string
	ArtURL   string
	Duration time.Duration
	Position time.Duration
}
