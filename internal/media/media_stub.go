//go:build !windows && !linux

package media

// Start is a no-op on unsupported platforms.
func Start(getState func() State, cb func(action string)) {}
