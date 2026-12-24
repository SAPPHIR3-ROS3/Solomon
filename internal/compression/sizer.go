package compression

import (
	"bytes"
	"compress/zlib"
	"hash/fnv"
	"math"
	"math/bits"
	"strings"
)

const (
	sizerSample    = 1000
	fingerprintMax = 2048
	similarBits    = 3
	ratioTolerance = 0.15
)

func OptimalCount(items []string, minimum, maximum int) int {
	maximum = min(maximum, len(items))
	if len(items) <= 8 {
		return maximum
	}
	items = sampleTexts(items, sizerSample)
	unique := countUnique(items)
	if unique <= 3 {
		return min(max(minimum, unique), maximum)
	}
	diversity := float64(unique) / float64(len(items))
	count := knee(bigramCurve(items))
	if count == 0 || diversity > 0.7 {
		count = max(count, int(float64(len(items))*(0.3+0.7*diversity)))
	}
	count = min(max(count, minimum), maximum)
	if count < maximum && losesVariety(items, count) {
		count = min(count*6/5, maximum)
	}
	return count
}

func sampleTexts(items []string, size int) []string {
	if len(items) <= size {
		return items
	}
	sampled := make([]string, size)
	for i := range sampled {
		sampled[i] = items[i*len(items)/size]
	}
	return sampled
}

func knee(curve []int) int {
	last := len(curve) - 1
	if last < 2 {
		return 0
	}
	rise := float64(curve[last] - curve[0])
	if rise == 0 {
		return 1
	}
	best, index := -1.0, 0
	for i, value := range curve {
		distance := float64(value-curve[0])/rise - float64(i)/float64(last)
		if distance > best {
			best, index = distance, i
		}
	}
	if best < 0.05 {
		return 0
	}
	return index + 1
}

func bigramCurve(items []string) []int {
	seen := map[[2]string]bool{}
	curve := make([]int, len(items))
	for i, item := range items {
		words := strings.Fields(strings.ToLower(item))
		if len(words) < 2 {
			seen[[2]string{strings.Join(words, "")}] = true
		}
		for j := 1; j < len(words); j++ {
			seen[[2]string{words[j-1], words[j]}] = true
		}
		curve[i] = len(seen)
	}
	return curve
}

func fingerprint(text string) uint64 {
	text = strings.ToLower(text[:min(len(text), fingerprintMax)])
	var votes [64]int
	for i := 0; i < max(1, len(text)-3); i++ {
		hash := fnv.New64a()
		hash.Write([]byte(text[i:min(i+4, len(text))]))
		value := mix(hash.Sum64())
		for bit := range votes {
			votes[bit] += int(value>>bit&1)*2 - 1
		}
	}
	var result uint64
	for bit, vote := range votes {
		if vote > 0 {
			result |= 1 << bit
		}
	}
	return result
}

func mix(value uint64) uint64 {
	value ^= value >> 33
	value *= 0xff51afd7ed558ccd
	value ^= value >> 33
	value *= 0xc4ceb9fe1a85ec53
	return value ^ value>>33
}

func countUnique(items []string) int {
	var clusters []uint64
next:
	for _, item := range items {
		value := fingerprint(item)
		for _, cluster := range clusters {
			if bits.OnesCount64(value^cluster) <= similarBits {
				continue next
			}
		}
		clusters = append(clusters, value)
	}
	return len(clusters)
}

func losesVariety(items []string, count int) bool {
	full := strings.Join(items, "\n")
	if len(full) < 200 {
		return false
	}
	return math.Abs(compressedRatio(full)-compressedRatio(strings.Join(items[:count], "\n"))) > ratioTolerance
}

func compressedRatio(text string) float64 {
	if text == "" {
		return 1
	}
	var buffer bytes.Buffer
	writer, err := zlib.NewWriterLevel(&buffer, zlib.BestSpeed)
	if err != nil {
		return 1
	}
	if _, err := writer.Write([]byte(text)); err != nil || writer.Close() != nil {
		return 1
	}
	return float64(buffer.Len()) / float64(len(text))
}
