package alphabet

import (
	"math"
	"math/bits"
	"sort"
)

const (
	maxGridDim = 64
	maxSeqLen  = 512

	// NumGridStats is the number of 2D grid statistics per letter.
	NumGridStats = 13

	// NumSeqStats is the number of 1D sequence statistics per letter.
	NumSeqStats = 13
)

// GridStatNames lists the 13 Category B 2D grid statistics in fixed order.
var GridStatNames = [NumGridStats]string{
	"B_RECT", "B_AP3", "B_LINE4", "B_SYMC", "B_SYMV", "B_SYMH", "B_PG",
	"B_ZIG5", "B_WAVE5", "B_X5", "B_RECT3", "B_CROSS5", "B_DIAMOND4",
}

// GridStatNeutral marks which grid statistics belong to Menu S (strictly shape-neutral).
var GridStatNeutral = [NumGridStats]bool{
	true, true, true, true, true, true, true,
	false, false, false, false, false, false,
}

// GridStatZeroBase marks count-based grid statistics where k < min_count equals 0.
var GridStatZeroBase = [NumGridStats]bool{
	true, true, true, false, false, false, true,
	true, true, true, true, true, true,
}

// SeqStatNames lists the 13 Category D 1D sequence statistics in fixed order.
var SeqStatNames = [NumSeqStats]string{
	"D_GAP_REG", "D_SPAN_MIN", "D_SYM1", "D_PG1", "D_RUN",
	"D_SYMW", "D_SYMW_ANYROW", "D_HALF", "D_ALT_BAL",
	"D_SEP_EQ", "D_SEP_L1", "D_F3A", "D_F3S",
}

// SeqStatNeutral marks which 1D statistics belong to Menu S (strictly shape-neutral).
var SeqStatNeutral = [NumSeqStats]bool{
	true, true, true, true, true,
	true, true, true, true,
	false, false, false, false,
}

// SeqStatZeroBase marks count/indicator 1D statistics where k < min_count equals 0.
var SeqStatZeroBase = [NumSeqStats]bool{
	false, false, false, true, false,
	true, true, false, false,
	true, false, true, true,
}

var bit64 [64]uint64

func init() {
	var v uint64 = 1
	for i := 0; i < 64; i++ {
		bit64[i] = v
		v <<= 1
	}
}

type gridScratch struct {
	rowBits [26][maxGridDim]uint64
	ptsR    [26][maxSeqLen]int
	ptsC    [26][maxSeqLen]int
	cnt     [26]int
	occ     [maxGridDim][maxGridDim]bool
	convC   [2 * maxGridDim][2 * maxGridDim]int
	convV   [2 * maxGridDim]int
	convH   [2 * maxGridDim]int
}

// ComputeGridStats evaluates all 13 Category B 2D statistics for every letter 0..25.
// Undefined entries (count < min_count) are returned as math.NaN().
func computeGridStats(g []int, R, C int, sc *gridScratch, out *[26][NumGridStats]float64) {
	sc.cnt = [26]int{}
	for l := 0; l < 26; l++ {
		for r := 0; r < R; r++ {
			sc.rowBits[l][r] = 0
		}
	}
	for r := 0; r < R; r++ {
		base := r * C
		for c := 0; c < C; c++ {
			v := g[base+c]
			if v >= 0 && v < 26 {
				idx := sc.cnt[v]
				sc.cnt[v] = idx + 1
				sc.ptsR[v][idx] = r
				sc.ptsC[v][idx] = c
				sc.rowBits[v][r] |= bit64[c]
			}
		}
	}

	R2 := 2*R - 1
	C2 := 2*C - 1
	nan := math.NaN()

	for l := 0; l < 26; l++ {
		for s := 0; s < NumGridStats; s++ {
			out[l][s] = nan
		}
		k := sc.cnt[l]
		if k < 3 {
			continue
		}

		rb := &sc.rowBits[l]
		pr := &sc.ptsR[l]
		pc := &sc.ptsC[l]

		for r := 0; r < R; r++ {
			for c := 0; c < C; c++ {
				sc.occ[r][c] = false
			}
		}
		for i := 0; i < k; i++ {
			sc.occ[pr[i]][pc[i]] = true
		}

		// 0: B_RECT (k>=4), 10: B_RECT3 (k>=6)
		if k >= 4 {
			rect, rect3 := 0, 0
			for r1 := 0; r1 < R; r1++ {
				b1 := rb[r1]
				if b1 == 0 {
					continue
				}
				for r2 := r1 + 1; r2 < R; r2++ {
					shared := b1 & rb[r2]
					if shared == 0 {
						continue
					}
					nsh := bits.OnesCount64(shared)
					if nsh >= 2 {
						rect += nsh * (nsh - 1) / 2
					}
					if nsh >= 3 {
						rect3++
					}
				}
			}
			out[l][0] = float64(rect)
			if k >= 6 {
				out[l][10] = float64(rect3)
			}
		}

		for sr := 0; sr < R2; sr++ {
			for sc2 := 0; sc2 < C2; sc2++ {
				sc.convC[sr][sc2] = 0
			}
			sc.convH[sr] = 0
		}
		for sc2 := 0; sc2 < C2; sc2++ {
			sc.convV[sc2] = 0
		}

		for i := 0; i < k; i++ {
			r1, c1 := pr[i], pc[i]
			sc.convC[2*r1][2*c1]++
			sc.convV[2*c1]++
			sc.convH[2*r1]++
		}

		ap3, line4 := 0, 0
		for i := 0; i < k; i++ {
			r1, c1 := pr[i], pc[i]
			for j := i + 1; j < k; j++ {
				r2, c2 := pr[j], pc[j]
				sr, sc2 := r1+r2, c1+c2
				sc.convC[sr][sc2] += 2
				if r1 == r2 {
					sc.convV[sc2] += 2
				}
				if c1 == c2 {
					sc.convH[sr] += 2
				}
				if ((sr | sc2) & 1) == 0 {
					if sc.occ[sr>>1][sc2>>1] {
						ap3++
					}
				}
				if k >= 4 {
					dr, dc := r2-r1, c2-c1
					q2r, q2c := r2+dr, c2+dc
					q3r, q3c := q2r+dr, q2c+dc
					if q2r >= 0 && q2r < R && q2c >= 0 && q2c < C &&
						q3r >= 0 && q3r < R && q3c >= 0 && q3c < C {
						if sc.occ[q2r][q2c] && sc.occ[q3r][q3c] {
							line4++
						}
					}
				}
			}
		}

		symc, pg := 0, 0
		for sr := 0; sr < R2; sr++ {
			for sc2 := 0; sc2 < C2; sc2++ {
				v := sc.convC[sr][sc2]
				if v > symc {
					symc = v
				}
				if k >= 4 && v >= 4 {
					pairs := v >> 1
					pg += pairs * (pairs - 1) / 2
				}
			}
		}
		symv := 0
		for sc2 := 0; sc2 < C2; sc2++ {
			if sc.convV[sc2] > symv {
				symv = sc.convV[sc2]
			}
		}
		symh := 0
		for sr := 0; sr < R2; sr++ {
			if sc.convH[sr] > symh {
				symh = sc.convH[sr]
			}
		}

		out[l][1] = float64(ap3)
		if k >= 4 {
			out[l][2] = float64(line4)
		}
		out[l][3] = float64(symc)
		out[l][4] = float64(symv)
		out[l][5] = float64(symh)
		if k >= 4 {
			out[l][6] = float64(pg)
		}

		// 7: B_ZIG5 (k>=5)
		if k >= 5 {
			zig5 := 0
			for r := 0; r < R-1; r++ {
				a, b := rb[r], rb[r+1]
				if a == 0 || b == 0 {
					continue
				}
				for s := 1; s <= 7; s++ {
					if 4*s >= C {
						break
					}
					m1 := a & (a >> (2 * s)) & (a >> (4 * s)) & (b >> s) & (b >> (3 * s))
					m2 := b & (b >> (2 * s)) & (b >> (4 * s)) & (a >> s) & (a >> (3 * s))
					zig5 += bits.OnesCount64(m1) + bits.OnesCount64(m2)
				}
			}
			out[l][7] = float64(zig5)

			// 8: B_WAVE5 (k>=5)
			wave5 := 0
			for r := 1; r < R-1; r++ {
				mid, up, dn := rb[r], rb[r-1], rb[r+1]
				if mid == 0 || up == 0 || dn == 0 {
					continue
				}
				for s := 1; s <= 8; s++ {
					if 4*s >= C {
						break
					}
					m1 := mid & (dn >> s) & (mid >> (2 * s)) & (up >> (3 * s)) & (mid >> (4 * s))
					m2 := mid & (up >> s) & (mid >> (2 * s)) & (dn >> (3 * s)) & (mid >> (4 * s))
					wave5 += bits.OnesCount64(m1) + bits.OnesCount64(m2)
				}
			}
			out[l][8] = float64(wave5)

			// 9: B_X5 (k>=5)
			x5 := 0
			for r := 0; r < R-2; r++ {
				if rb[r] == 0 {
					continue
				}
				for a := 1; r+2*a < R; a++ {
					topbot := rb[r] & rb[r+2*a]
					mid := rb[r+a]
					if topbot == 0 || mid == 0 {
						continue
					}
					for b := 1; 2*b < C; b++ {
						hit := topbot & (topbot >> (2 * b)) & (mid >> b)
						if hit != 0 {
							x5 += bits.OnesCount64(hit)
						}
					}
				}
			}
			out[l][9] = float64(x5)
		}

		// 11: B_CROSS5 (k>=5), 12: B_DIAMOND4 (k>=4)
		if k >= 4 {
			diam4, cross5 := 0, 0
			for r := 1; r < R-1; r++ {
				mid := rb[r]
				if mid == 0 {
					continue
				}
				maxA := r
				if R-1-r < maxA {
					maxA = R - 1 - r
				}
				for a := 1; a <= maxA; a++ {
					vert := rb[r-a] & rb[r+a]
					for vert != 0 {
						c := bits.TrailingZeros64(vert)
						vert &= vert - 1
						maxB := c
						if C-1-c < maxB {
							maxB = C - 1 - c
						}
						pairsB := 0
						for b := 1; b <= maxB; b++ {
							if (mid&bit64[c-b]) != 0 && (mid&bit64[c+b]) != 0 {
								pairsB++
							}
						}
						diam4 += pairsB
						if k >= 5 && (mid&bit64[c]) != 0 {
							cross5 += pairsB
						}
					}
				}
			}
			out[l][12] = float64(diam4)
			if k >= 5 {
				out[l][11] = float64(cross5)
			}
		}
	}
}

type seqScratch struct {
	pos      [26][maxSeqLen]int
	cnt      [26]int
	sym1Tab  [2 * maxSeqLen]int
	wRows    [maxSeqLen]uint64
	pairMask [maxSeqLen]uint64
	cntA     [26]int
	cntB     [26]int
}

func sort26Desc(a *[26]int) {
	// Insertion sort on 26 ints: zero allocations, faster than sort.Ints.
	for i := 1; i < 26; i++ {
		v := a[i]
		j := i - 1
		for j >= 0 && a[j] < v {
			a[j+1] = a[j]
			j--
		}
		a[j+1] = v
	}
}

// computeSeqStats evaluates all 13 Category D 1D statistics for every letter 0..25.
func computeSeqStats(seq []int, sc *seqScratch, out *[26][NumSeqStats]float64) {
	n := len(seq)
	n2 := 2*n - 1
	halfLo := n / 2
	halfHi := (n + 1) / 2
	wMax := n / 2
	if wMax > 48 {
		wMax = 48
	}

	sc.cnt = [26]int{}
	for i, v := range seq {
		if v >= 0 && v < 26 {
			idx := sc.cnt[v]
			sc.cnt[v] = idx + 1
			sc.pos[v][idx] = i
		}
	}

	nan := math.NaN()
	for l := 0; l < 26; l++ {
		for s := 0; s < NumSeqStats; s++ {
			out[l][s] = nan
		}
		k := sc.cnt[l]
		p := &sc.pos[l]

		if k >= 2 {
			h1, h2 := 0, 0
			for i := 0; i < k; i++ {
				if p[i] < halfLo {
					h1++
				} else if p[i] >= halfHi {
					h2++
				}
			}
			diff := h1 - h2
			if diff < 0 {
				diff = -diff
			}
			out[l][7] = float64(diff)
		}
		if k < 3 {
			continue
		}

		// 0: D_GAP_REG, 1: D_SPAN_MIN, 4: D_RUN
		ng := k - 1
		sumG, sumG2 := 0.0, 0.0
		bestRun, curRun, prevD := 1, 1, -1
		for j := 0; j < ng; j++ {
			d := p[j+1] - p[j]
			fd := float64(d)
			sumG += fd
			sumG2 += fd * fd
			if j > 0 && d == prevD {
				curRun++
				if curRun > bestRun {
					bestRun = curRun
				}
			} else {
				curRun = 1
			}
			prevD = d
		}
		meanG := sumG / float64(ng)
		varG := sumG2/float64(ng) - meanG*meanG
		if varG < 0 {
			varG = 0
		}
		out[l][0] = -(math.Sqrt(varG) / meanG)
		out[l][1] = -float64(p[k-1]-p[0]) / float64(n)
		out[l][4] = float64(bestRun)

		// 2: D_SYM1, 3: D_PG1
		for s := 0; s < n2; s++ {
			sc.sym1Tab[s] = 0
		}
		for i := 0; i < k; i++ {
			sc.sym1Tab[2*p[i]]++
		}
		for i := 0; i < k; i++ {
			pi := p[i]
			for j := i + 1; j < k; j++ {
				sc.sym1Tab[pi+p[j]] += 2
			}
		}
		sym1, pg1 := 0, 0
		for s := 0; s < n2; s++ {
			v := sc.sym1Tab[s]
			if v > sym1 {
				sym1 = v
			}
			if k >= 4 && v >= 4 {
				pairs := v >> 1
				pg1 += pairs * (pairs - 1) / 2
			}
		}
		out[l][2] = float64(sym1)
		if k >= 4 {
			out[l][3] = float64(pg1)
		}

		// 5: D_SYMW, 6: D_SYMW_ANYROW
		if k >= 4 {
			symw, symwAny := 0, 0
			for w := 5; w <= wMax; w++ {
				H := n / w
				rAll := (n + w - 1) / w
				for r := 0; r < rAll; r++ {
					sc.wRows[r] = 0
				}
				for i := 0; i < k; i++ {
					sc.wRows[p[i]/w] |= bit64[p[i]%w]
				}
				halfC := w / 2
				anyPairRows := 0
				for r := 0; r < rAll; r++ {
					rb := sc.wRows[r]
					var pm uint64
					if rb != 0 {
						for c := 0; c < halfC; c++ {
							if (rb&bit64[c]) != 0 && (rb&bit64[w-1-c]) != 0 {
								pm |= bit64[c]
							}
						}
					}
					sc.pairMask[r] = pm
					if pm != 0 {
						anyPairRows++
					}
				}
				if anyPairRows < 2 {
					continue
				}
				foundAny := false
				for r1 := 0; r1 < rAll && !foundAny; r1++ {
					if sc.pairMask[r1] == 0 {
						continue
					}
					for r2 := r1 + 1; r2 < rAll; r2++ {
						if (sc.pairMask[r1] & sc.pairMask[r2]) != 0 {
							foundAny = true
							break
						}
					}
				}
				if foundAny {
					symwAny++
				}
				if H >= 3 {
					foundFull := false
					for r1 := 0; r1 < H/2; r1++ {
						r2 := H - 1 - r1
						if r1 < r2 && (sc.pairMask[r1]&sc.pairMask[r2]) != 0 {
							foundFull = true
							break
						}
					}
					if foundFull {
						symw++
					}
				}
			}
			out[l][5] = float64(symw)
			out[l][6] = float64(symwAny)
		}

		// 8: D_ALT_BAL, 9: D_SEP_EQ, 10: D_SEP_L1
		lenA, lenB, prev := 0, 0, 0
		for seg := 0; seg <= k; seg++ {
			end := n
			if seg < k {
				end = p[seg]
			}
			slen := end - prev
			if (seg & 1) == 0 {
				lenA += slen
			} else {
				lenB += slen
			}
			prev = end + 1
		}
		diffAB := lenA - lenB
		if diffAB < 0 {
			diffAB = -diffAB
		}
		out[l][8] = -float64(diffAB)
		if diffAB <= 2 {
			sc.cntA = [26]int{}
			sc.cntB = [26]int{}
			prev = 0
			for seg := 0; seg <= k; seg++ {
				end := n
				if seg < k {
					end = p[seg]
				}
				dst := &sc.cntA
				if (seg & 1) != 0 {
					dst = &sc.cntB
				}
				for i := prev; i < end; i++ {
					dst[seq[i]]++
				}
				prev = end + 1
			}
			sort26Desc(&sc.cntA)
			sort26Desc(&sc.cntB)
			l1 := 0
			for u := 0; u < 26; u++ {
				d := sc.cntA[u] - sc.cntB[u]
				if d < 0 {
					d = -d
				}
				l1 += d
			}
			if diffAB == 0 && l1 == 0 {
				out[l][9] = 1.0
			} else {
				out[l][9] = 0.0
			}
			out[l][10] = -float64(l1)
		} else {
			out[l][9] = 0.0
			out[l][10] = -1000.0
		}

		// 11: D_F3A, 12: D_F3S
		if k >= 4 {
			f3a := 0
			for j := 0; j <= k-4; j++ {
				g0 := p[j+1] - p[j] - 1
				g2 := p[j+3] - p[j+2] - 1
				if g0 == g2 && g0 >= 10 {
					f3a++
				}
			}
			f3s := 0.0
			g0 := p[1] - p[0] - 1
			g2 := p[3] - p[2] - 1
			if g0 == g2 && g0 >= 10 {
				f3s = 1.0
			}
			out[l][11] = float64(f3a)
			out[l][12] = f3s
		}
	}
}

// upperTailPvals computes exact tie-inclusive upper-tail empirical p-values
// for vals[M][26] (row 0 = observed Kryptos, rows 1..M-1 = nulls).
func upperTailPvals(vals [][26]float64, zeroBase bool) [][26]float64 {
	M := len(vals)
	p := make([][26]float64, M)
	col := make([]float64, M)
	sorted := make([]float64, M)
	valid := make([]bool, M)
	mf := float64(M)

	for l := 0; l < 26; l++ {
		anyValid := false
		for b := 0; b < M; b++ {
			v := vals[b][l]
			if math.IsNaN(v) {
				if zeroBase {
					col[b] = 0.0
					valid[b] = true
					anyValid = true
				} else {
					col[b] = math.Inf(-1)
					valid[b] = false
				}
			} else {
				col[b] = v
				valid[b] = true
				anyValid = true
			}
		}
		if !anyValid {
			for b := 0; b < M; b++ {
				p[b][l] = 1.0
			}
			continue
		}
		copy(sorted, col)
		sort.Float64s(sorted)
		for b := 0; b < M; b++ {
			if !zeroBase && !valid[b] {
				p[b][l] = 1.0
				continue
			}
			v := col[b]
			nLess := sort.SearchFloat64s(sorted, v)
			p[b][l] = float64(M-nLess) / mf
		}
	}
	return p
}

// lowerTailPvals computes exact tie-inclusive lower-tail empirical p-values.
func lowerTailPvals(vals [][26]float64) [][26]float64 {
	M := len(vals)
	neg := make([][26]float64, M)
	for b := 0; b < M; b++ {
		for l := 0; l < 26; l++ {
			neg[b][l] = -vals[b][l]
		}
	}
	return upperTailPvals(neg, false)
}
