package events

import "testing"

// The ring holds what retention keeps: day after day, the sweep before a day's first write empties every partition
// whose day is past retention, as Log.sweep does, and then the partition the day writes to holds nothing but that day,
// and every day retention keeps is still there. A ring one shorter fails it.
func TestTheRingHoldsWhatRetentionKeeps(t *testing.T) {
	t.Parallel()
	if !ringHolds(Ring, retentionDays) {
		t.Fatalf("a ring of %d loses a day of the %d retention keeps, or mixes two days in a partition", Ring,
			retentionDays)
	}
	if ringHolds(retentionDays, retentionDays) {
		t.Errorf("a ring of %d holds %d days kept and today's: the test can't tell a ring too short", retentionDays,
			retentionDays)
	}
}

// ringHolds plays a ring of size partitions through several of its turns, keeping retention days before today, and
// says whether each day's partition held only that day when it was written, and every kept day was still there.
func ringHolds(size, retention int) bool {
	held := make([]int, size) // the day each partition holds; -1 for none
	for i := range held {
		held[i] = -1
	}
	const first = 20_000 // days since the epoch, a while ago
	for day := first; day < first+5*size; day++ {
		oldest := day - retention
		for r, d := range held {
			if d >= 0 && d < oldest {
				held[r] = -1
			}
		}
		if d := held[day%size]; d >= 0 && d != day {
			return false
		}
		held[day%size] = day
		for kept := max(oldest, first); kept <= day; kept++ {
			if held[kept%size] != kept {
				return false
			}
		}
	}
	return true
}
