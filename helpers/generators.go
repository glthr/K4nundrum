package helpers

import (
	"crypto/rand"
	"strings"
)

// Split splits the ciphertext based on a separator
// and returns non-empty segments
func Split(ciphertext string, separator rune) []string {
	return strings.FieldsFunc(ciphertext, func(s rune) bool {
		return s == separator
	})
}

// GenerateRandomString generates pseudo-K4s: size letters drawn uniformly
// and independently from A to Z, with the cryptographic generator.
// Random bytes are read in batches; a byte of 234 or more (9 x 26) is
// rejected, so that every letter keeps the same probability.
func GenerateRandomString(size int) string {
	const (
		charSet = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
		limit   = 256 - 256%len(charSet)
	)

	letters := make([]byte, 0, size)
	buffer := make([]byte, size+size/4+8)

	for len(letters) < size {
		if _, err := rand.Read(buffer); err != nil {
			panic(err)
		}

		for _, b := range buffer {
			if int(b) >= limit {
				continue
			}
			letters = append(letters, charSet[int(b)%len(charSet)])
			if len(letters) == size {
				break
			}
		}
	}

	return string(letters)
}

func permute(input []string, start int, ch chan []string) {
	if start == len(input)-1 {
		temp := make([]string, len(input))
		copy(temp, input)
		ch <- temp
		return
	}

	for i := start; i < len(input); i++ {
		input[start], input[i] = input[i], input[start]
		permute(input, start+1, ch)
		input[start], input[i] = input[i], input[start]
	}
}

// GeneratePermutations generates permutations of text segments
func GeneratePermutations(input []string) <-chan []string {
	ch := make(chan []string)
	go func() {
		defer close(ch)
		permute(input, 0, ch)
	}()
	return ch
}
