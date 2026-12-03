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
	CoverKey string // Subsonic coverArt id (BETA Discord cover feature)
	Duration time.Duration
	Position time.Duration
}
