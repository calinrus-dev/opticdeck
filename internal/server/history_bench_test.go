package server

import (
	"testing"
	"time"

	"github.com/calinrus-dev/vassago/internal/model"
)

// Measure steady-state writes after the timeline reaches its retention limit.
func BenchmarkFullTimeline(b *testing.B) {
	s := &Server{startedAt: time.Now()}
	entry := model.ReportEntry{Kind: "action", Action: "click", TargetName: "Apply changes", OK: true}
	for range maxHistoryEntries {
		s.recordEntryLocked(entry)
	}
	b.ReportAllocs()
	for b.Loop() {
		s.recordEntryLocked(entry)
	}
}
