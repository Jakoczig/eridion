package journal

// Source identity is OS-stable across process restarts; path alone is not identity.
type Source struct {
	ID, Path, Identity string
	Size               int64
}
type Checkpoint struct {
	Source       Source
	Offset       int64
	Sequence     uint64
	Head, Anchor []byte
	Discard      bool
}
type Record struct {
	Event Event
	Phase Phase
	// Publishable is the outbound-publication evidence, stricter than Phase:
	// the whole record was appended after this reader first observed its
	// file. Initial contents of any file (startup, rollover, restored,
	// copied, replaced or truncated) and records spanning that point never
	// publish automatically. Gameplay uses Phase.
	Publishable bool
}
type Durable interface {
	Resume(Source) (Checkpoint, error)
	CommitRecords([]Record, Checkpoint) error
}
