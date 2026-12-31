//go:build !linux && !windows

package gameinstall

// Candidates: no supported store on this platform; the player can locate
// the folder.
func Candidates() ([]Candidate, error) { return nil, nil }
