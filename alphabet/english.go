package alphabet

import (
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"io/fs"
	"math/bits"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Public-domain English unigram and bigram transition weights (per 1,000,000),
// measured on 20,000,000 letters of cleaned Project Gutenberg English prose.
var englishUnigram = [26]int{
	79597, 15285, 24793, 43475, 125563, 23347, 20393, 63720, 68072, 1345, 8149, 41142, 25461,
	68637, 76110, 17028, 980, 58876, 62855, 91884, 28412, 9583, 23671, 1526, 19448, 648,
}

var englishBigram = [26][26]int{
	// A
	{1766, 22983, 43301, 53985, 989, 13570, 21548, 5618, 42591, 1051, 17067, 79443, 33879, 210554, 1224, 21952, 754, 102814, 105867, 129777, 12378, 28323, 14320, 809, 31144, 2293},
	// B
	{81434, 7887, 527, 1191, 321049, 576, 196, 1610, 42876, 5473, 85, 106240, 1233, 458, 117833, 357, 13, 78722, 16958, 9277, 132966, 1040, 1390, 16, 70593, 0},
	// C
	{130880, 702, 18624, 1303, 171776, 950, 607, 179044, 49877, 81, 64504, 40917, 855, 534, 180682, 1097, 1541, 43754, 3624, 68590, 33046, 240, 1168, 6, 5546, 52},
	// D
	{98174, 39463, 19342, 26648, 127383, 26724, 16155, 45043, 115188, 3614, 3010, 24267, 27331, 25208, 85760, 15124, 1498, 31456, 70129, 110822, 21922, 6036, 39230, 107, 20274, 92},
	// E
	{85776, 19573, 36203, 91641, 40155, 25952, 15063, 23044, 32358, 2001, 3756, 46877, 37401, 90319, 27299, 23707, 2319, 140420, 98854, 69571, 5067, 18108, 37484, 7818, 18869, 365},
	// F
	{105468, 10931, 14695, 8065, 85361, 50606, 7305, 27170, 99691, 2221, 1221, 36482, 18587, 5039, 179501, 10766, 544, 85652, 23161, 159779, 38921, 2703, 15634, 19, 10337, 141},
	// G
	{111964, 14375, 9891, 9413, 138248, 14956, 18281, 161187, 75887, 1253, 1017, 39357, 14257, 19245, 101269, 8108, 655, 80068, 43709, 72898, 35616, 1787, 19500, 81, 6877, 101},
	// H
	{168599, 4204, 3522, 2745, 462133, 4078, 1868, 8621, 138603, 459, 345, 3706, 6310, 3776, 84910, 2541, 210, 13894, 9027, 48574, 13883, 544, 7609, 56, 9759, 24},
	// I
	{20639, 8144, 54398, 44341, 38381, 25695, 34307, 6505, 2813, 231, 9048, 57091, 43784, 261658, 43302, 9009, 572, 44212, 125639, 132483, 1684, 23453, 6716, 2876, 139, 2880},
	// J
	{168284, 781, 372, 74, 166536, 149, 297, 781, 16100, 223, 74, 335, 595, 744, 306116, 74, 74, 1227, 744, 372, 335490, 112, 297, 0, 149, 0},
	// K
	{69619, 12922, 8597, 7185, 336745, 13966, 4179, 24851, 147584, 1203, 1080, 26771, 10898, 100275, 40424, 6541, 620, 5841, 74393, 49107, 8455, 2405, 26679, 282, 19347, 31},
	// L
	{104504, 10328, 8444, 73160, 167487, 22770, 4879, 9118, 118062, 700, 8382, 145651, 12047, 4808, 99151, 9109, 337, 6136, 31694, 42434, 17723, 6554, 12848, 103, 83298, 273},
	// M
	{184486, 29753, 4984, 4316, 259616, 7651, 3148, 10765, 101591, 736, 515, 4562, 23232, 8095, 114404, 49036, 393, 13635, 34989, 36359, 38649, 1084, 12816, 86, 55066, 33},
	// N
	{55362, 10036, 42720, 185438, 96376, 13690, 122878, 19922, 48500, 1937, 10704, 12806, 10420, 13134, 84225, 6323, 1503, 5137, 53461, 157131, 8756, 4664, 17782, 661, 16107, 327},
	// O
	{17021, 15310, 15680, 23632, 7806, 106938, 10344, 14084, 15760, 778, 14302, 37038, 64546, 141025, 41875, 20359, 473, 117999, 39219, 72814, 137286, 18430, 57565, 1272, 7813, 631},
	// P
	{131480, 4114, 2375, 1820, 186258, 3814, 937, 28399, 71184, 294, 523, 97997, 5209, 1342, 137831, 59765, 188, 126878, 29095, 52885, 42185, 408, 7335, 41, 7614, 29},
	// Q
	{867, 102, 102, 204, 204, 255, 0, 102, 153, 0, 0, 663, 51, 51, 255, 0, 204, 102, 357, 204, 994084, 1428, 561, 0, 51, 0},
	// R
	{94801, 13825, 21258, 39527, 233403, 14260, 13390, 18779, 95041, 1416, 12598, 18663, 26600, 27009, 101640, 12089, 630, 22997, 69454, 79212, 19360, 7982, 18620, 489, 36830, 127},
	// S
	{99117, 19567, 29871, 11348, 114669, 18629, 8262, 81896, 82472, 1885, 8716, 19188, 21833, 16409, 87690, 35086, 2324, 8206, 70503, 179756, 34810, 3300, 36442, 165, 7637, 219},
	// T
	{61363, 11751, 11245, 6990, 85366, 9881, 3990, 362433, 85189, 1042, 1771, 20006, 11241, 6819, 116712, 5586, 515, 31450, 38464, 61778, 19415, 1300, 28341, 59, 17075, 218},
	// U
	{27740, 19314, 43369, 25925, 29885, 7683, 52907, 6011, 29855, 442, 4554, 100728, 33436, 118122, 4957, 52270, 120, 150301, 130314, 148471, 547, 1598, 7618, 866, 1795, 1172},
	// V
	{73109, 219, 386, 2703, 705153, 167, 120, 318, 153924, 36, 21, 203, 329, 1315, 49035, 303, 21, 950, 835, 1284, 1863, 313, 282, 26, 7080, 5},
	// W
	{212156, 5519, 3853, 6780, 157632, 4993, 1791, 196586, 172849, 562, 1001, 9480, 6746, 42093, 102929, 2645, 239, 13461, 21498, 19395, 2119, 708, 9165, 11, 5724, 65},
	// X
	{80046, 6193, 141284, 5963, 82241, 10223, 2457, 28932, 123853, 688, 524, 3834, 7733, 3997, 18611, 195446, 3539, 2097, 10452, 188893, 11533, 19954, 13663, 31389, 6357, 98},
	// Y
	{88026, 38226, 30775, 27353, 76228, 33685, 14889, 43049, 58578, 3311, 4702, 25684, 38040, 18390, 184029, 23890, 1561, 19123, 93083, 98004, 7952, 5013, 57248, 216, 8613, 332},
	// Z
	{177502, 3860, 4864, 8261, 428660, 3243, 2085, 6717, 95429, 1081, 4787, 48873, 5559, 2239, 60068, 1235, 309, 3165, 8184, 8261, 12585, 2857, 5636, 0, 35207, 69333},
}

var (
	uniCDF [26]int
	biCDF  [26][26]int
)

func init() {
	acc := 0
	for i := 0; i < 26; i++ {
		acc += englishUnigram[i]
		uniCDF[i] = acc
	}
	for r := 0; r < 26; r++ {
		acc = 0
		for c := 0; c < 26; c++ {
			acc += englishBigram[r][c]
			biCDF[r][c] = acc
		}
	}
}

// xoshiro256** deterministic PRNG (pure uint64 arithmetic; seeded via SplitMix64).
type prng struct {
	s [4]uint64
}

func splitMix64(x *uint64) uint64 {
	*x += 0x9e3779b97f4a7c15
	z := *x
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func newPRNG(seed uint64) *prng {
	if seed == 0 {
		var buf [8]byte
		if _, err := rand.Read(buf[:]); err != nil {
			panic(err)
		}
		seed = binary.LittleEndian.Uint64(buf[:])
	}
	x := seed
	var p prng
	p.s[0] = splitMix64(&x)
	p.s[1] = splitMix64(&x)
	p.s[2] = splitMix64(&x)
	p.s[3] = splitMix64(&x)
	return &p
}

func (p *prng) nextUint64() uint64 {
	res := bits.RotateLeft64(p.s[1]*5, 7) * 9
	t := p.s[1] << 17
	p.s[2] ^= p.s[0]
	p.s[3] ^= p.s[1]
	p.s[1] ^= p.s[2]
	p.s[0] ^= p.s[3]
	p.s[2] ^= t
	p.s[3] = bits.RotateLeft64(p.s[3], 45)
	return res
}

const inv2Pow53 = 1.0 / (1 << 53)

func (p *prng) float64() float64 {
	return float64(p.nextUint64()>>11) * inv2Pow53
}

// intn returns a uniform integer in [0, n) for n > 0.
func (p *prng) intn(n int) int {
	v := int(p.float64() * float64(n))
	if v >= n {
		return n - 1
	}
	if v < 0 {
		return 0
	}
	return v
}

func (p *prng) shuffle(a []int) {
	for i := len(a) - 1; i > 0; i-- {
		j := p.intn(i + 1)
		a[i], a[j] = a[j], a[i]
	}
}

func sampleCDF(cdf *[26]int, u int) int {
	lo, hi := 0, 25
	for lo < hi {
		mid := (lo + hi) / 2
		if cdf[mid] <= u {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	return lo
}

// generateEnglishMarkov fills dst with a 1st-order English bigram Markov sequence.
func generateEnglishMarkov(r *prng, dst []int) {
	if len(dst) == 0 {
		return
	}
	cur := sampleCDF(&uniCDF, r.intn(1000000))
	dst[0] = cur
	for i := 1; i < len(dst); i++ {
		cur = sampleCDF(&biCDF[cur], r.intn(1000000))
		dst[i] = cur
	}
}

type bookSlice struct {
	shard  int
	offset int
	length int
}

// CorpusSource supplies independent English plaintexts (K1p:63, K2p:369, K3p:336)
// either from the built-in English bigram Markov model or from a user-supplied
// text file / corpus_v2 directory.
type CorpusSource struct {
	Label   string
	plain   []int          // non-nil when loaded from a single text file
	shards  map[int][]byte // non-nil when loaded from corpus_v2
	books   []bookSlice
	isV2    bool
	isPlain bool
}

// LoadCorpusSource opens an optional corpus path (empty string = built-in English bigram model).
func LoadCorpusSource(corpusPath string) (*CorpusSource, error) {
	if corpusPath == "" {
		return &CorpusSource{Label: "built-in English bigram Markov model"}, nil
	}
	abs, err := filepath.Abs(filepath.Clean(corpusPath))
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return nil, err
	}
	if info.IsDir() {
		fsys := os.DirFS(abs)
		tsvBytes, err := fs.ReadFile(fsys, "splits/test.tsv")
		if err != nil {
			return nil, fmt.Errorf("corpus directory missing splits/test.tsv: %w", err)
		}
		var books []bookSlice
		lines := strings.Split(string(tsvBytes), "\n")
		for idx, ln := range lines {
			if idx == 0 || strings.TrimSpace(ln) == "" {
				continue
			}
			parts := strings.Split(strings.TrimSpace(ln), "\t")
			if len(parts) < 4 {
				continue
			}
			sh, err1 := strconv.Atoi(parts[1])
			off, err2 := strconv.Atoi(parts[2])
			nlet, err3 := strconv.Atoi(parts[3])
			if err1 != nil || err2 != nil || err3 != nil {
				continue
			}
			if sh < 2 && nlet >= 80000 {
				books = append(books, bookSlice{shard: sh, offset: off, length: nlet})
			}
		}
		if len(books) < 20 {
			return nil, fmt.Errorf("too few qualifying books (%d) in corpus_v2 shards 0..1", len(books))
		}
		shards := make(map[int][]byte)
		for sh := 0; sh < 2; sh++ {
			name := fmt.Sprintf("clean/shard_%04d.txt", sh)
			data, err := fs.ReadFile(fsys, name)
			if err != nil {
				return nil, fmt.Errorf("reading %s: %w", name, err)
			}
			shards[sh] = data
		}
		return &CorpusSource{
			Label:  fmt.Sprintf("corpus_v2 test split (%d books, shards 0..1)", len(books)),
			shards: shards,
			books:  books,
			isV2:   true,
		}, nil
	}

	// Single plain-text file.
	fsys := os.DirFS(filepath.Dir(abs))
	raw, err := fs.ReadFile(fsys, filepath.Base(abs))
	if err != nil {
		return nil, err
	}
	plain := make([]int, 0, len(raw))
	for _, b := range raw {
		if b >= 'A' && b <= 'Z' {
			plain = append(plain, int(b-'A'))
		} else if b >= 'a' && b <= 'z' {
			plain = append(plain, int(b-'a'))
		}
	}
	if len(plain) < 2000 {
		return nil, fmt.Errorf("corpus file %s has only %d A-Z letters (need >= 2000)", corpusPath, len(plain))
	}
	return &CorpusSource{
		Label:   fmt.Sprintf("text corpus %s (%d letters)", filepath.Base(abs), len(plain)),
		plain:   plain,
		isPlain: true,
	}, nil
}

// SampleTriples produces nDraws independent (K1p:63, K2p:369, K3p:336) plaintext triples.
func (cs *CorpusSource) SampleTriples(nDraws int, seed uint64) ([][]int, [][]int, [][]int) {
	r := newPRNG(seed)
	k1 := make([][]int, nDraws)
	k2 := make([][]int, nDraws)
	k3 := make([][]int, nDraws)

	if cs.isV2 {
		nb := len(cs.books)
		reps := (nDraws + nb - 1) / nb
		totalSlots := 3 * reps
		dests := [][][]int{k1, k2, k3}
		lens := [3]int{63, 369, 336}
		for sec := 0; sec < 3; sec++ {
			order := make([]int, nb)
			for i := range order {
				order[i] = i
			}
			r.shuffle(order)
			slen := lens[sec]
			for d := 0; d < nDraws; d++ {
				bk := cs.books[order[d%nb]]
				rep := d / nb
				slot := sec*reps + rep
				blk := bk.length / totalSlots
				jitter := 0
				if blk > slen {
					jitter = r.intn(blk - slen)
				}
				start := bk.offset + slot*blk + jitter
				raw := cs.shards[bk.shard][start : start+slen]
				buf := make([]int, slen)
				for i, b := range raw {
					buf[i] = int(b - 'A')
				}
				dests[sec][d] = buf
			}
		}
		return k1, k2, k3
	}

	if cs.isPlain {
		n := len(cs.plain)
		for d := 0; d < nDraws; d++ {
			k1[d] = make([]int, 63)
			k2[d] = make([]int, 369)
			k3[d] = make([]int, 336)
			copy(k1[d], cs.plain[r.intn(n-63):])
			copy(k2[d], cs.plain[r.intn(n-369):])
			copy(k3[d], cs.plain[r.intn(n-336):])
		}
		return k1, k2, k3
	}

	// Built-in English bigram Markov model.
	for d := 0; d < nDraws; d++ {
		k1[d] = make([]int, 63)
		k2[d] = make([]int, 369)
		k3[d] = make([]int, 336)
		generateEnglishMarkov(r, k1[d])
		generateEnglishMarkov(r, k2[d])
		generateEnglishMarkov(r, k3[d])
	}
	return k1, k2, k3
}
