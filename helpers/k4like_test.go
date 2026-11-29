package helpers

import (
	mathrand "math/rand"
	"strings"
	"testing"

	"github.com/glthr/K4nundrum/frequencies"
	"github.com/glthr/K4nundrum/groups"
)

const k4Text = "OBKRUOXOGHULBSOLIFBBWFLRVQQPRNGKSSOTWTQSJQSSEKZZWATJKLUDIAWINFBNYPVTTMZFPKWGDKZXTJCDIGKUHUAUEKCAR"

// k4LikeByGroupsAnalysis is the reference: the groups analysis of main.go
// (every permutation of the segments, the collections with identical shapes)
// followed by the K4-like conditions of Record
func k4LikeByGroupsAnalysis(text string, separator rune) bool {
	for i := 0; i+1 < len(text); i++ {
		if text[i] == byte(separator) && text[i+1] == byte(separator) {
			return false
		}
	}

	generator := groups.GetGroupsGenerator()
	found := false
	for permutation := range GeneratePermutations(Split(text, separator)) {
		if found {
			continue // drain the channel
		}
		for _, collection := range generator.GetSuitableCollections(permutation) {
			if !frequencies.HaveIdenticalShapes(collection) {
				continue
			}
			if segmentsAreAppropriatelySized(collection.Groups) &&
				groupsAlternate(text, collection.Groups) {
				found = true
				break
			}
		}
	}

	return found
}

func TestSplitsIntoK4LikeGroups(t *testing.T) {
	tests := []struct {
		name      string
		text      string
		separator rune
		want      bool
	}{
		{"K4 and W", k4Text, 'W', true},
		{"K4 and D", k4Text, 'D', false},
		{"two alternating groups of single letters", "ABCXDEFXGHIXJKL", 'X', true},
		{"three alternating groups", "AABXCCDXEEFXGHIXJKLXMNO", 'X', true},
		{"a segment of 2 letters", "ABXDEFXGHIXJK", 'X', false},
		{"a doubled separator", "ABCXXDEFXGHIXJKL", 'X', false},
		{"no separator", "ABCDEFGHIJKL", 'X', false},
		{"groups of different lengths", "ABCXDEFGXHIJXKLM", 'X', false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := SplitsIntoK4LikeGroups(tc.text, tc.separator); got != tc.want {
				t.Errorf("direct check: expected %t, got %t", tc.want, got)
			}
			if got := k4LikeByGroupsAnalysis(tc.text, tc.separator); got != tc.want {
				t.Errorf("groups analysis: expected %t, got %t", tc.want, got)
			}
		})
	}
}

// TestSplitsIntoK4LikeGroupsMatchesGroupsAnalysis compares the direct check
// with the groups analysis on random texts. Small alphabets make identical
// shapes, and so K4-like groups, frequent enough to test both answers.
func TestSplitsIntoK4LikeGroupsMatchesGroupsAnalysis(t *testing.T) {
	rng := mathrand.New(mathrand.NewSource(97))
	positives, compared := 0, 0

	for trial := 0; trial < 4000; trial++ {
		alphabet := "ABCDEFGHIJKLMNOPQRSTUVWXYZ"[:3+rng.Intn(4)]
		length := 12 + rng.Intn(28)

		var sb strings.Builder
		for i := 0; i < length; i++ {
			sb.WriteByte(alphabet[rng.Intn(len(alphabet))])
		}
		text := sb.String()

		for _, separator := range alphabet {
			// keep the permutations of the reference affordable
			if n := strings.Count(text, string(separator)); n < 1 || n > 6 {
				continue
			}

			want := k4LikeByGroupsAnalysis(text, separator)
			if got := SplitsIntoK4LikeGroups(text, separator); got != want {
				t.Fatalf("%s, separator %c: direct check %t, groups analysis %t",
					text, separator, got, want)
			}

			compared++
			if want {
				positives++
			}
		}
	}

	if positives < 20 {
		t.Fatalf("too few K4-like cases to compare (%d of %d)", positives, compared)
	}
	t.Logf("%d texts and separators compared, %d K4-like", compared, positives)
}
