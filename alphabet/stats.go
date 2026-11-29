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

var (
	bit64        [64]uint64
	lowMask64    [65]uint64
	interiorMask [65]uint64 // bits 1..C-2 set for grid width C
)

func init() {
	var v uint64 = 1
	for i := 0; i < 64; i++ {
		bit64[i] = v
		lowMask64[i+1] = lowMask64[i] | v
		v <<= 1
	}
	for c := 3; c <= 64; c++ {
		interiorMask[c] = lowMask64[c-1] &^ uint64(1)
	}
}

type gridScratch struct {
	rowBits [26][maxGridDim]uint64
	ptsR    [26][maxSeqLen]int
	ptsC    [26][maxSeqLen]int
	cnt     [26]int
	convC   [(2 * maxGridDim) * (2 * maxGridDim)]int
	convV   [2 * maxGridDim]int
	convH   [2 * maxGridDim]int
	dirtyC  [(2 * maxGridDim) * (2 * maxGridDim)]int
	dirtyV  [2 * maxGridDim]int
	dirtyH  [2 * maxGridDim]int
}

// computeGridStats evaluates all 13 Category B 2D statistics for every letter 0..25.
// Uses bitmasks, hardware bit-reversal/popcount, and dirty-list accumulation for
// zero-allocation high-throughput evaluation across millions of draws.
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

	C2 := 2*C - 1
	nan := math.NaN()
	intMask := interiorMask[C]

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

		// Pair & diagonal convolution using dirty lists (avoids clearing R2*C2 zeros)
		nDC, nDV, nDH := 0, 0, 0
		for i := 0; i < k; i++ {
			r1, c1 := pr[i], pc[i]
			idxC := (2*r1)*C2 + (2 * c1)
			if sc.convC[idxC] == 0 {
				sc.dirtyC[nDC] = idxC
				nDC++
			}
			sc.convC[idxC]++

			idxV := 2 * c1
			if sc.convV[idxV] == 0 {
				sc.dirtyV[nDV] = idxV
				nDV++
			}
			sc.convV[idxV]++

			idxH := 2 * r1
			if sc.convH[idxH] == 0 {
				sc.dirtyH[nDH] = idxH
				nDH++
			}
			sc.convH[idxH]++
		}

		ap3, line4 := 0, 0
		for i := 0; i < k; i++ {
			r1, c1 := pr[i], pc[i]
			for j := i + 1; j < k; j++ {
				r2, c2 := pr[j], pc[j]
				sr, sc2 := r1+r2, c1+c2
				idxC := sr*C2 + sc2
				if sc.convC[idxC] == 0 {
					sc.dirtyC[nDC] = idxC
					nDC++
				}
				sc.convC[idxC] += 2
				if r1 == r2 {
					if sc.convV[sc2] == 0 {
						sc.dirtyV[nDV] = sc2
						nDV++
					}
					sc.convV[sc2] += 2
				}
				if c1 == c2 {
					if sc.convH[sr] == 0 {
						sc.dirtyH[nDH] = sr
						nDH++
					}
					sc.convH[sr] += 2
				}
				if ((sr | sc2) & 1) == 0 {
					if (rb[sr>>1] & bit64[sc2>>1]) != 0 {
						ap3++
					}
				}
				if k >= 4 {
					dr, dc := r2-r1, c2-c1
					q2r, q2c := r2+dr, c2+dc
					q3r, q3c := q2r+dr, q2c+dc
					if q2r >= 0 && q2r < R && q2c >= 0 && q2c < C &&
						q3r >= 0 && q3r < R && q3c >= 0 && q3c < C {
						if (rb[q2r]&bit64[q2c]) != 0 && (rb[q3r]&bit64[q3c]) != 0 {
							line4++
						}
					}
				}
			}
		}

		symc, pg := 0, 0
		for d := 0; d < nDC; d++ {
			idx := sc.dirtyC[d]
			v := sc.convC[idx]
			sc.convC[idx] = 0
			if v > symc {
				symc = v
			}
			if k >= 4 && v >= 4 {
				pairs := v >> 1
				pg += pairs * (pairs - 1) / 2
			}
		}
		symv := 0
		for d := 0; d < nDV; d++ {
			idx := sc.dirtyV[d]
			v := sc.convV[idx]
			sc.convV[idx] = 0
			if v > symv {
				symv = v
			}
		}
		symh := 0
		for d := 0; d < nDH; d++ {
			idx := sc.dirtyH[d]
			v := sc.convH[idx]
			sc.convH[idx] = 0
			if v > symh {
				symh = v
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

		// 7: B_ZIG5, 8: B_WAVE5, 9: B_X5 (k>=5)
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

			x5 := 0
			for r := 0; r < R-2; r++ {
				if rb[r] == 0 {
					continue
				}
				for a := 1; r+2*a < R; a++ {
					topbot := rb[r] & rb[r+2*a]
					mid := rb[r+a]
					if mid == 0 || bits.OnesCount64(topbot) < 2 {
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

		// 11: B_CROSS5 (k>=5), 12: B_DIAMOND4 (k>=4) via hardware Reverse64 + OnesCount64
		if k >= 4 && R >= 3 && C >= 3 {
			diam4, cross5 := 0, 0
			for r := 1; r < R-1; r++ {
				mid := rb[r]
				if bits.OnesCount64(mid) < 2 {
					continue
				}
				revMid := bits.Reverse64(mid)
				maxA := r
				if R-1-r < maxA {
					maxA = R - 1 - r
				}
				for a := 1; a <= maxA; a++ {
					vert := rb[r-a] & rb[r+a] & intMask
					for vert != 0 {
						c := bits.TrailingZeros64(vert)
						vert &= vert - 1
						// Bit (b-1) of (mid >> (c+1)) is bit (c+b) of mid;
						// bit (b-1) of (revMid >> (64-c)) is bit (c-b) of mid (since 1 <= c <= C-2).
						pairsB := bits.OnesCount64((mid >> (c + 1)) & (revMid >> (64 - c)))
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
		} else if k >= 4 {
			out[l][12] = 0
			if k >= 5 {
				out[l][11] = 0
			}
		}
	}
}

type seqScratch struct {
	pos      [26][maxSeqLen]int
	cnt      [26]int
	sym1Tab  [2 * maxSeqLen]int
	dirty1   [2 * maxSeqLen]int
	wRows    [maxSeqLen]uint64
	pairMask [maxSeqLen]uint64
	touchedR [maxSeqLen]int
	cntA     [26]int
	cntB     [26]int
}

func sort26Desc(a *[26]int) {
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
// Uses Reverse64 bitmasks for width-blind SYMW (zero division, O(1) per row) and dirty-list SYM1.
func computeSeqStats(seq []int, sc *seqScratch, out *[26][NumSeqStats]float64) {
	n := len(seq)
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

		// 2: D_SYM1, 3: D_PG1 using dirty list
		nD1 := 0
		for i := 0; i < k; i++ {
			idx := 2 * p[i]
			if sc.sym1Tab[idx] == 0 {
				sc.dirty1[nD1] = idx
				nD1++
			}
			sc.sym1Tab[idx]++
		}
		for i := 0; i < k; i++ {
			pi := p[i]
			for j := i + 1; j < k; j++ {
				idx := pi + p[j]
				if sc.sym1Tab[idx] == 0 {
					sc.dirty1[nD1] = idx
					nD1++
				}
				sc.sym1Tab[idx] += 2
			}
		}
		sym1, pg1 := 0, 0
		for d := 0; d < nD1; d++ {
			idx := sc.dirty1[d]
			v := sc.sym1Tab[idx]
			sc.sym1Tab[idx] = 0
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

		// 5: D_SYMW, 6: D_SYMW_ANYROW via incremental row/col + Reverse64 bitmask
		if k >= 4 {
			symw, symwAny := 0, 0
			for w := 5; w <= wMax; w++ {
				H := n / w
				halfC := w / 2
				hMask := lowMask64[halfC]
				shift := 64 - w

				r, rowStart, rowEnd := 0, 0, w
				nTR := 0
				for i := 0; i < k; i++ {
					pi := p[i]
					for pi >= rowEnd {
						r++
						rowStart = rowEnd
						rowEnd += w
					}
					if sc.wRows[r] == 0 {
						sc.touchedR[nTR] = r
						nTR++
					}
					sc.wRows[r] |= bit64[pi-rowStart]
				}

				nPR := 0
				for ti := 0; ti < nTR; ti++ {
					rr := sc.touchedR[ti]
					rb := sc.wRows[rr]
					sc.wRows[rr] = 0
					pm := rb & (bits.Reverse64(rb) >> shift) & hMask
					if pm != 0 {
						sc.pairMask[rr] = pm
						sc.touchedR[nPR] = rr
						nPR++
					}
				}
				if nPR >= 2 {
					foundAny := false
					for a := 0; a < nPR && !foundAny; a++ {
						pmA := sc.pairMask[sc.touchedR[a]]
						for b := a + 1; b < nPR; b++ {
							if (pmA & sc.pairMask[sc.touchedR[b]]) != 0 {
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
						halfH := H / 2
						for a := 0; a < nPR; a++ {
							r1 := sc.touchedR[a]
							if r1 >= halfH {
								break
							}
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
					for a := 0; a < nPR; a++ {
						sc.pairMask[sc.touchedR[a]] = 0
					}
				} else if nPR == 1 {
					sc.pairMask[sc.touchedR[0]] = 0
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
