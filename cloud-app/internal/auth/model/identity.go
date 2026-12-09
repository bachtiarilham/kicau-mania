// Package model defines authenticated identities independently of HTTP and storage.
package model

type UserIdentity struct {
	UserID        string
	ActiveRole    string
	ActiveArenaID *string
}
type EngineIdentity struct{ ArenaID, EngineID string }
