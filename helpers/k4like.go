package helpers

import "sort"

// SplitsIntoK4LikeGroups reports whether the separator splits the text into
// K4-like groups, the pattern observed with K4 and W: the segments (the runs
// of letters between two separators), assigned in turn to g groups (segment i
// to group i mod g, for some g from 2 to the number of segments), give groups
// with the same number of letters and identical letter frequency distribution
// shapes, and no segment is shorter than 3 letters. A doubled separator
// excludes the text.
//
// It is the condition that the groups analysis counts as "K4-like" (every
// permutation of the segments, the collections with identical shapes, then
// the size and alternation checks of Record), computed directly: alternating
// groups are fixed by their number, so no permutation is needed.
func SplitsIntoK4LikeGroups(text string, separator rune) bool {
	sep := byte(separator)
	for i := 0; i+1 < len(text); i++ {
		if text[i] == sep && text[i+1] == sep {
			return false
		}
	}

	segments := Split(text, separator)
	for _, segment := range segments {
		if len(segment) < 3 {
			return false
		}
	}

	for g := 2; g <= len(segments); g++ {
		if alternatingGroupsHaveSameShape(segments, g) {
			return true
		}
	}

	return false
}

// alternatingGroupsHaveSameShape reports whether the segments, assigned in
// turn to g groups, give groups of the same length with identical letter
// frequency distribution shapes
func alternatingGroupsHaveSameShape(segments []string, g int) bool {
	counts := make([][26]int, g)
	lengths := make([]int, g)

	for i, segment := range segments {
		k := i % g
		lengths[k] += len(segment)
		for j := 0; j < len(segment); j++ {
			if c := segment[j]; c >= 'A' && c <= 'Z' {
				counts[k][c-'A']++
			}
		}
	}

	for k := 1; k < g; k++ {
		if lengths[k] != lengths[0] {
			return false
		}
	}

	// the shape of a group: its letter counts, sorted, letters abstracted away
	shape := func(c [26]int) [26]int {
		sort.Sort(sort.Reverse(sort.IntSlice(c[:])))
		return c
	}

	first := shape(counts[0])
	for k := 1; k < g; k++ {
		if shape(counts[k]) != first {
			return false
		}
	}

	return true
}
