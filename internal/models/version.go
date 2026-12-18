package models

// VersionInfo is the build information returned by /version.
type VersionInfo struct {
	Version string `json:"version"`
	GitHash string `json:"git_hash"`
}
