package model

// Days is a length of time in whole days: how long something is kept.
type Days int

// Years is n years in days, counting leap years (365.25 days each).
func Years(n int) Days { return Days(n * 36525 / 100) }

// Versioned is implemented by the struct definitionc generates from a Definition that keeps versions: crud writes
// one version per accepted change and purges those older than KeepVersions.
type Versioned interface {
	KeepVersions() Days
}
