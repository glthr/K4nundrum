package alphabet

import (
	"fmt"
	"math"
	"os"
	"sort"
	"strings"
	"sync"
)

// StreamingThreshold switches RunAudit from the exact pooled in-memory engine
// to the O(1)-memory 3-stage split-sample streaming engine for large draw counts
// (e.g., --draws 1000000).
const StreamingThreshold = 10000

const (
	histFlatSize = 128  // fast direct-indexed histogram for small integer values 0..127
	calFlatSize  = 1024 // fast direct-indexed histogram for rawMin rank numerators 0..1023
	gapScale     = 10000.0
	streamBlk    = 512 // fixed deterministic draw-block size (independent of --workers)
)

// statMeta describes one fixed raw statistic within a section.
type statMeta struct {
	name     string
	cat      string // "A", "B", "C", "D"
	layer    string // "CT", "PT"
	neutral  bool
	lower    bool // true for A_LOW
	zeroBase bool
	isGapReg bool // true for D_GAP_REG (scaled by gapScale)
	spanLen  int  // >0 for D_SPAN_MIN (scaled by spanLen to exact integer -span)
}

// buildSectionMeta returns the exact ordered list of raw statistics for a section,
// matching evaluateSection's exact order and semantics.
func buildSectionMeta(sec string, hasPT, includeCounts bool, p Panel) []statMeta {
	var out []statMeta
	seqLen := map[string]int{"K1": 63, "K2": 369, "K3": 336, "K4": 97}[sec]

	if includeCounts {
		out = append(out,
			statMeta{name: sec + "c:A_LOW", cat: "A", layer: "CT", neutral: true, lower: true},
			statMeta{name: sec + "c:A_HIGH", cat: "A", layer: "CT", neutral: true},
		)
		if hasPT && sec != "K3" {
			out = append(out,
				statMeta{name: sec + "p:A_LOW", cat: "A", layer: "PT", neutral: true, lower: true},
				statMeta{name: sec + "p:A_HIGH", cat: "A", layer: "PT", neutral: true},
			)
		}
	}

	// Category B: 2D grids
	for si := 0; si < NumGridStats; si++ {
		out = append(out, statMeta{
			name: sec + "c_eng:" + GridStatNames[si], cat: "B", layer: "CT",
			neutral: GridStatNeutral[si], zeroBase: GridStatZeroBase[si],
		})
	}
	if hasPT {
		switch sec {
		case "K1", "K2":
			for si := 0; si < NumGridStats; si++ {
				out = append(out, statMeta{
					name: sec + "p_eng:" + GridStatNames[si], cat: "B", layer: "PT",
					neutral: GridStatNeutral[si], zeroBase: GridStatZeroBase[si],
				})
			}
		case "K3":
			for _, w := range []int{8, 14, 24, 31, 42} {
				tag := fmt.Sprintf("K3p_w%d:", w)
				for si := 0; si < NumGridStats; si++ {
					out = append(out, statMeta{
						name: tag + GridStatNames[si], cat: "B", layer: "PT",
						neutral: GridStatNeutral[si], zeroBase: GridStatZeroBase[si],
					})
				}
			}
		}
	}

	// Category C: Boundaries & Landmarks (fixed order matching computeCatC)
	cBase := []string{"C_CENTER", "C_END", "C_MED_CTR"}
	if len(p.AdjQ[sec]) > 0 || len(p.AdjQ[sec+"c"]) > 0 {
		cBase = append(cBase, "C_ADJ_Q")
	}
	if len(p.Templates[sec].MarginIdx) > 0 {
		cBase = append(cBase, "C_MARGIN")
	}
	if sec == "K4" {
		cBase = append(cBase, "C_CRIB_ABUT", "C_CRIB_AVOID")
	}
	sort.Strings(cBase)
	for _, cname := range cBase {
		neutral := cname != "C_CRIB_AVOID" && cname != "C_CRIB_ABUT"
		out = append(out, statMeta{name: sec + "c:" + cname, cat: "C", layer: "CT", neutral: neutral, zeroBase: true})
	}
	if hasPT {
		cPT := []string{"C_CENTER", "C_END", "C_MED_CTR"}
		if (sec == "K1" || sec == "K2") && len(p.AdjQ[sec]) > 0 {
			cPT = append(cPT, "C_ADJ_Q")
		}
		if sec == "K1" || sec == "K2" {
			cPT = append(cPT, "C_MARGIN")
		}
		sort.Strings(cPT)
		for _, cname := range cPT {
			out = append(out, statMeta{name: sec + "p:" + cname, cat: "C", layer: "PT", neutral: true, zeroBase: true})
		}
	}

	// Category D: 1D sequences
	addD := func(prefix, layer string) {
		for si := 0; si < NumSeqStats; si++ {
			sm := statMeta{
				name: prefix + ":" + SeqStatNames[si], cat: "D", layer: layer,
				neutral: SeqStatNeutral[si], zeroBase: SeqStatZeroBase[si],
			}
			switch si {
			case 0:
				sm.isGapReg = true
			case 1:
				sm.spanLen = seqLen
			}
			out = append(out, sm)
		}
	}
	addD(sec+"c", "CT")
	if hasPT {
		addD(sec+"p", "PT")
	}
	return out
}

// encodeStat converts a float64 stat observation into an exact sortable integer key.
// Returns (key, valid). When valid==false and zeroBase==true, caller treats key as 0.
func encodeStat(m statMeta, v float64) (int, bool) {
	if math.IsNaN(v) {
		if m.zeroBase {
			return 0, true
		}
		return 0, false
	}
	if m.isGapReg {
		return int(math.Round(v * gapScale)), true
	}
	if m.spanLen > 0 {
		return int(math.Round(v * float64(m.spanLen))), true
	}
	return int(math.Round(v)), true
}

// compactHist accumulates integer value counts with O(1) array indexing for [0, flatLen)
// and a fallback map for negative or larger keys.
type compactHist struct {
	flat  []int
	extra map[int]int
	nanCt int
}

func newCompactHist(flatLen int) compactHist {
	return compactHist{flat: make([]int, flatLen)}
}

func (h *compactHist) add(key int, valid bool) {
	if !valid {
		h.nanCt++
		return
	}
	if key >= 0 && key < len(h.flat) {
		h.flat[key]++
		return
	}
	if h.extra == nil {
		h.extra = make(map[int]int)
	}
	h.extra[key]++
}

func (h *compactHist) merge(other *compactHist) {
	h.nanCt += other.nanCt
	for i, c := range other.flat {
		h.flat[i] += c
	}
	if len(other.extra) > 0 {
		if h.extra == nil {
			h.extra = make(map[int]int, len(other.extra))
		}
		for k, c := range other.extra {
			h.extra[k] += c
		}
	}
}

type cdfPair struct {
	key int
	cum int // count of ref draws >= key (upper tail) or <= key (lower tail)
}

// frozenCDF answers exact empirical tail rank queries in O(1) time for compact
// integer ranges and O(log U) inline binary search otherwise.
type frozenCDF struct {
	total    int
	lower    bool
	zeroBase bool
	pairs    []cdfPair // sorted ascending by key
	fastBase int
	fastRank []int
}

func (c *frozenCDF) tailRankSearch(key int) int {
	n := len(c.pairs)
	if n == 0 {
		return c.total + 1
	}
	if c.lower {
		// count of ref keys <= key: largest idx with pairs[idx].key <= key
		lo, hi := 0, n
		for lo < hi {
			mid := (lo + hi) >> 1
			if c.pairs[mid].key <= key {
				lo = mid + 1
			} else {
				hi = mid
			}
		}
		idx := lo - 1
		if idx < 0 {
			return 1
		}
		return 1 + c.pairs[idx].cum
	}
	// upper tail: count of ref keys >= key: smallest idx with pairs[idx].key >= key
	lo, hi := 0, n
	for lo < hi {
		mid := (lo + hi) >> 1
		if c.pairs[mid].key < key {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	if lo >= n {
		return 1
	}
	return 1 + c.pairs[lo].cum
}

func (h *compactHist) freeze(total int, lower, zeroBase bool) frozenCDF {
	var keys []int
	for i, c := range h.flat {
		if c > 0 {
			keys = append(keys, i)
		}
	}
	for k, c := range h.extra {
		if c > 0 {
			keys = append(keys, k)
		}
	}
	sort.Ints(keys)
	pairs := make([]cdfPair, len(keys))
	getCount := func(k int) int {
		if k >= 0 && k < len(h.flat) {
			return h.flat[k]
		}
		return h.extra[k]
	}
	if lower {
		acc := 0
		for i, k := range keys {
			acc += getCount(k)
			pairs[i] = cdfPair{key: k, cum: acc}
		}
	} else {
		acc := 0
		for i := len(keys) - 1; i >= 0; i-- {
			k := keys[i]
			acc += getCount(k)
			pairs[i] = cdfPair{key: k, cum: acc}
		}
	}
	fc := frozenCDF{total: total, lower: lower, zeroBase: zeroBase, pairs: pairs}
	if len(pairs) > 0 {
		minK := pairs[0].key
		maxK := pairs[len(pairs)-1].key
		span := maxK - minK
		if span >= 0 && span <= 512 {
			fc.fastBase = minK
			fc.fastRank = make([]int, span+1)
			for k := minK; k <= maxK; k++ {
				fc.fastRank[k-minK] = fc.tailRankSearch(k)
			}
		}
	}
	return fc
}

// tailRank returns the exact integer numerator r in [1, total+1] such that
// p = r / (total + 1) for a new out-of-sample observation (key, valid).
func (c *frozenCDF) tailRank(key int, valid bool) int {
	if !valid && !c.zeroBase {
		return c.total + 1
	}
	if len(c.fastRank) > 0 {
		off := key - c.fastBase
		if off < 0 {
			if c.lower {
				return 1
			}
			return 1 + c.pairs[0].cum
		}
		if off >= len(c.fastRank) {
			if c.lower {
				return 1 + c.pairs[len(c.pairs)-1].cum
			}
			return 1
		}
		return c.fastRank[off]
	}
	return c.tailRankSearch(key)
}

// evalCatCOne computes Category C stats for a single draw into dst[statOffset..].
func evalCatCOne(seq []int, adjQ, margin, k4Cribs, k4Abut []int, names []string, dst [][26]float64, off int) {
	n := len(seq)
	var cnt [26]int
	for _, v := range seq {
		cnt[v]++
	}
	var endA, ctrA, medA, adjA, margA, avoidA, abutA [26]float64
	endA[seq[0]] += 1.0
	endA[seq[n-1]] += 1.0

	if n%2 == 1 {
		mid := n / 2
		ml := seq[mid]
		ctrA[ml] = 1.0
		if cnt[ml] >= 3 && cnt[ml]%2 == 1 {
			left := 0
			for i := 0; i < mid; i++ {
				if seq[i] == ml {
					left++
				}
			}
			if left == (cnt[ml]-1)/2 {
				medA[ml] = 1.0
			}
		}
	} else {
		for _, mid := range []int{n/2 - 1, n / 2} {
			ml := seq[mid]
			ctrA[ml] += 1.0
			if cnt[ml] >= 3 && cnt[ml]%2 == 1 {
				left := 0
				for i := 0; i < mid; i++ {
					if seq[i] == ml {
						left++
					}
				}
				if left == (cnt[ml]-1)/2 {
					medA[ml] = 1.0
				}
			}
		}
	}
	for _, idx := range adjQ {
		adjA[seq[idx]] += 1.0
	}
	for _, idx := range margin {
		margA[seq[idx]] += 1.0
	}
	if len(k4Cribs) > 0 {
		var inCrib [26]int
		for _, idx := range k4Cribs {
			inCrib[seq[idx]]++
		}
		for l := 0; l < 26; l++ {
			if cnt[l] >= 1 && inCrib[l] == 0 {
				avoidA[l] = float64(cnt[l])
			}
		}
	}
	for _, idx := range k4Abut {
		abutA[seq[idx]] += 1.0
	}
	nan := math.NaN()
	for l := 0; l < 26; l++ {
		if cnt[l] == 0 {
			endA[l] = nan
			ctrA[l] = nan
			adjA[l] = nan
			margA[l] = nan
			abutA[l] = nan
		}
	}
	for i, nm := range names {
		switch nm {
		case "C_ADJ_Q":
			dst[off+i] = adjA
		case "C_CENTER":
			dst[off+i] = ctrA
		case "C_CRIB_ABUT":
			dst[off+i] = abutA
		case "C_CRIB_AVOID":
			dst[off+i] = avoidA
		case "C_END":
			dst[off+i] = endA
		case "C_MARGIN":
			dst[off+i] = margA
		case "C_MED_CTR":
			dst[off+i] = medA
		}
	}
}

type sectionWorkerBuf struct {
	gSc   gridScratch
	dSc   seqScratch
	gOut  [26][NumGridStats]float64
	dOut  [26][NumSeqStats]float64
	gBuf  []int
	vals  [][26]float64 // [nStats][26]
	cCTNm []string
	cPTNm []string
}

func newSectionWorkerBuf(sec string, hasPT, includeCounts bool, p Panel, nStats int) *sectionWorkerBuf {
	cCT := []string{"C_CENTER", "C_END", "C_MED_CTR"}
	if len(p.AdjQ[sec]) > 0 || len(p.AdjQ[sec+"c"]) > 0 {
		cCT = append(cCT, "C_ADJ_Q")
	}
	if len(p.Templates[sec].MarginIdx) > 0 {
		cCT = append(cCT, "C_MARGIN")
	}
	if sec == "K4" {
		cCT = append(cCT, "C_CRIB_ABUT", "C_CRIB_AVOID")
	}
	sort.Strings(cCT)

	var cPT []string
	if hasPT {
		cPT = []string{"C_CENTER", "C_END", "C_MED_CTR"}
		if (sec == "K1" || sec == "K2") && len(p.AdjQ[sec]) > 0 {
			cPT = append(cPT, "C_ADJ_Q")
		}
		if sec == "K1" || sec == "K2" {
			cPT = append(cPT, "C_MARGIN")
		}
		sort.Strings(cPT)
	}
	_ = includeCounts
	return &sectionWorkerBuf{
		gBuf:  make([]int, 42*42),
		vals:  make([][26]float64, nStats),
		cCTNm: cCT,
		cPTNm: cPT,
	}
}

// evalSectionOne computes all raw statistics for a single draw of section sec into wb.vals.
func evalSectionOne(sec string, seqCT, seqPT []int, p Panel, includeCounts bool, wb *sectionWorkerBuf) {
	pos := 0
	if includeCounts {
		var cCT [26]float64
		for _, v := range seqCT {
			cCT[v] += 1.0
		}
		wb.vals[pos] = cCT
		wb.vals[pos+1] = cCT
		pos += 2
		if seqPT != nil && sec != "K3" {
			var cPT [26]float64
			for _, v := range seqPT {
				cPT[v] += 1.0
			}
			wb.vals[pos] = cPT
			wb.vals[pos+1] = cPT
			pos += 2
		}
	}

	// Category B
	tpl := p.Templates[sec]
	FillEngravedGrid(seqCT, tpl, wb.gBuf[:tpl.Rows*tpl.Cols])
	computeGridStats(wb.gBuf[:tpl.Rows*tpl.Cols], tpl.Rows, tpl.Cols, &wb.gSc, &wb.gOut)
	for si := 0; si < NumGridStats; si++ {
		for l := 0; l < 26; l++ {
			wb.vals[pos+si][l] = wb.gOut[l][si]
		}
	}
	pos += NumGridStats

	if seqPT != nil {
		switch sec {
		case "K1", "K2":
			FillEngravedGrid(seqPT, tpl, wb.gBuf[:tpl.Rows*tpl.Cols])
			computeGridStats(wb.gBuf[:tpl.Rows*tpl.Cols], tpl.Rows, tpl.Cols, &wb.gSc, &wb.gOut)
			for si := 0; si < NumGridStats; si++ {
				for l := 0; l < 26; l++ {
					wb.vals[pos+si][l] = wb.gOut[l][si]
				}
			}
			pos += NumGridStats
		case "K3":
			for _, w := range []int{8, 14, 24, 31, 42} {
				R := FillConstGrid(seqPT, w, wb.gBuf)
				computeGridStats(wb.gBuf[:R*w], R, w, &wb.gSc, &wb.gOut)
				for si := 0; si < NumGridStats; si++ {
					for l := 0; l < 26; l++ {
						wb.vals[pos+si][l] = wb.gOut[l][si]
					}
				}
				pos += NumGridStats
			}
		}
	}

	// Category C
	adjCT := p.AdjQ[sec]
	if adjCT == nil {
		adjCT = p.AdjQ[sec+"c"]
	}
	var cribs, abut []int
	if sec == "K4" {
		cribs = p.K4CribIdx
		abut = p.K4CribAbutIdx
	}
	evalCatCOne(seqCT, adjCT, tpl.MarginIdx, cribs, abut, wb.cCTNm, wb.vals, pos)
	pos += len(wb.cCTNm)
	if seqPT != nil {
		var adjPT, margPT []int
		if sec == "K1" || sec == "K2" {
			adjPT = p.AdjQ[sec]
			margPT = tpl.MarginIdx
		}
		evalCatCOne(seqPT, adjPT, margPT, nil, nil, wb.cPTNm, wb.vals, pos)
		pos += len(wb.cPTNm)
	}

	// Category D
	computeSeqStats(seqCT, &wb.dSc, &wb.dOut)
	for si := 0; si < NumSeqStats; si++ {
		for l := 0; l < 26; l++ {
			wb.vals[pos+si][l] = wb.dOut[l][si]
		}
	}
	pos += NumSeqStats
	if seqPT != nil {
		computeSeqStats(seqPT, &wb.dSc, &wb.dOut)
		for si := 0; si < NumSeqStats; si++ {
			for l := 0; l < 26; l++ {
				wb.vals[pos+si][l] = wb.dOut[l][si]
			}
		}
	}
}

// streamMenuDef defines one within-section subset of statistics whose min-p is calibrated.
type streamMenuDef struct {
	id         int
	name       string
	cat        string
	layer      string
	neutral    bool
	excludeSfx string
}

func streamMenuDefs(includeCounts bool) []streamMenuDef {
	defs := []streamMenuDef{
		{name: "menu_M_both"},
		{name: "menu_S_both", neutral: true},
		{name: "menu_M_no_ZIG5", excludeSfx: ":B_ZIG5"},
		{name: "menu_M_ct", layer: "CT"},
		{name: "menu_S_ct", layer: "CT", neutral: true},
		{name: "cat_B_full", cat: "B"},
		{name: "cat_B_neutral", cat: "B", neutral: true},
		{name: "cat_C_base", cat: "C", neutral: true},
		{name: "cat_D_full", cat: "D"},
		{name: "cat_D_neutral", cat: "D", neutral: true},
	}
	if includeCounts {
		defs = append(defs,
			streamMenuDef{name: "cat_A_only", cat: "A", neutral: true},
			streamMenuDef{name: "cat_C_full", cat: "C"},
		)
	}
	for i := range defs {
		defs[i].id = i
	}
	return defs
}

// generateEnglishOne generates one independent (K1p, K2p, K3p) triple using deterministic PRNG r.
func (cs *CorpusSource) sampleOneTriple(r *prng, k1p, k2p, k3p []int) {
	if cs.isV2 {
		nb := len(cs.books)
		dests := [3][]int{k1p, k2p, k3p}
		for sec := 0; sec < 3; sec++ {
			bk := cs.books[r.intn(nb)]
			slen := len(dests[sec])
			start := bk.offset + r.intn(bk.length-slen)
			raw := cs.shards[bk.shard][start : start+slen]
			for i, b := range raw {
				dests[sec][i] = int(b - 'A')
			}
		}
		return
	}
	if cs.isPlain {
		n := len(cs.plain)
		copy(k1p, cs.plain[r.intn(n-63):])
		copy(k2p, cs.plain[r.intn(n-369):])
		copy(k3p, cs.plain[r.intn(n-336):])
		return
	}
	generateEnglishMarkov(r, k1p)
	generateEnglishMarkov(r, k2p)
	generateEnglishMarkov(r, k3p)
}

// runStreamEngine runs the 3-stage split-sample O(1)-memory streaming engine for one null family
// (either Null G with both G_unif + G_shuf, or Null P count-conditioned permutations).
type streamOutput struct {
	modesPrimary map[string]ModeSummary
	modesShuf    map[string]ModeSummary
	k1Abs        K1AbsenceSummary
	nullExamples []NullStory
	refDraws     int
}

func runStreamEngine(
	panel Panel,
	cs *CorpusSource,
	nEval int,
	seed uint64,
	workers int,
	isNullP bool,
	verbose bool,
) streamOutput {
	// Stage sizes: 100,000 disjoint draws each for Stage 1 (p_raw CDF) and Stage 2 (p_cal CDF)
	// when nEval >= 100,000, scaling smoothly for smaller streaming runs.
	nRef1 := 100000
	nRef2 := 100000
	if nEval < nRef1 {
		nRef1 = nEval
		nRef2 = nEval
	}
	includeCounts := !isNullP
	secNames := [4]string{"K1", "K2", "K3", "K4"}
	hasPT := [4]bool{true, true, true, false}

	// Build metadata and menu stat-index lists per section.
	var meta [4][]statMeta
	for si, sec := range secNames {
		meta[si] = buildSectionMeta(sec, hasPT[si], includeCounts, panel)
	}
	// For Null G_shuf, K4 reuses K4's Category A CDF from G_unif and uses shuffled K4 for B/C/D.
	menus := streamMenuDefs(includeCounts)
	nMenus := len(menus)
	menuIdx := make([][][]int, 4) // [sec][menu] -> slice of stat indices
	for si := 0; si < 4; si++ {
		menuIdx[si] = make([][]int, nMenus)
		for mi, md := range menus {
			for stIdx, st := range meta[si] {
				if md.cat != "" && st.cat != md.cat {
					continue
				}
				if md.layer != "" && st.layer != md.layer {
					continue
				}
				if md.neutral && !st.neutral {
					continue
				}
				if md.excludeSfx != "" && strings.HasSuffix(st.name, md.excludeSfx) {
					continue
				}
				menuIdx[si][mi] = append(menuIdx[si][mi], stIdx)
			}
			// Sort lexicographically by stat name so tie-breaking on bestStat matches pooled RunAudit.
			idxs := menuIdx[si][mi]
			sort.Slice(idxs, func(i, j int) bool {
				return meta[si][idxs[i]].name < meta[si][idxs[j]].name
			})
		}
	}
	// Map menu name -> menu index for fast access
	mID := make(map[string]int, nMenus)
	for _, md := range menus {
		mID[md.name] = md.id
	}

	// Helper to generate one sculpture inside a worker for block-deterministic PRNG r.
	genSculpture := func(r *prng, k1p, k1c, k2p, k2c, k3p, k3c, k4u, k4s []int) {
		if isNullP {
			copy(k1c, panel.K1cCodes)
			r.shuffle(k1c)
			copy(k1p, panel.K1pCodes)
			r.shuffle(k1p)
			copy(k2c, panel.K2cCodes)
			r.shuffle(k2c)
			copy(k2p, panel.K2pCodes)
			r.shuffle(k2p)
			copy(k3c, panel.K3cCodes)
			r.shuffle(k3c)
			copy(k3p, panel.K3pCodes)
			r.shuffle(k3p)
			copy(k4u, panel.K4cCodes)
			r.shuffle(k4u)
			return
		}
		cs.sampleOneTriple(r, k1p, k2p, k3p)
		KAVigEncrypt(k1p, "PALIMPSEST", k1c)
		KAVigEncrypt(k2p, "ABSCISSA", k2c)
		for j := 0; j < 336; j++ {
			k3c[j] = k3p[panel.K3EncPerm[j]]
		}
		for j := 0; j < 97; j++ {
			k4u[j] = r.intn(26)
		}
		copy(k4s, panel.K4cCodes)
		r.shuffle(k4s)
	}

	familyTag := "Null G"
	if isNullP {
		familyTag = "Null P"
	}

	// =========================================================================
	// STAGE 1: Build exact raw-statistic CDFs across nRef1 independent draws
	// =========================================================================
	if verbose {
		fmt.Fprintf(os.Stderr, "[%s] Stage 1/3: building exact raw CDFs (%d draws, %d workers)...\n", familyTag, nRef1, workers)
	}
	var hists [4][][26]compactHist
	for si := 0; si < 4; si++ {
		hists[si] = make([][26]compactHist, len(meta[si]))
		for st := range hists[si] {
			for l := 0; l < 26; l++ {
				hists[si][st][l] = newCompactHist(histFlatSize)
			}
		}
	}
	var histsK4Shuf [][26]compactHist
	if !isNullP {
		histsK4Shuf = make([][26]compactHist, len(meta[3]))
		for st := range histsK4Shuf {
			for l := 0; l < 26; l++ {
				histsK4Shuf[st][l] = newCompactHist(histFlatSize)
			}
		}
	}

	runParallelBlocks := func(nTotal int, stageSalt uint64, fn func(wID, lo int, r *prng, nInBlk int)) {
		nBlocks := (nTotal + streamBlk - 1) / streamBlk
		var blkMu sync.Mutex
		nextBlk := 0
		var wg sync.WaitGroup
		for w := 0; w < workers; w++ {
			wg.Add(1)
			go func(wID int) {
				defer wg.Done()
				for {
					blkMu.Lock()
					bIdx := nextBlk
					nextBlk++
					blkMu.Unlock()
					if bIdx >= nBlocks {
						return
					}
					lo := bIdx * streamBlk
					hi := lo + streamBlk
					if hi > nTotal {
						hi = nTotal
					}
					// Unique deterministic seed per block (independent of worker scheduling)
					// built without signed-to-unsigned integer cast (gosec G115 clean).
					var bx uint64
					rem := bIdx
					for rem >= 1024 {
						bx += 1024
						rem -= 1024
					}
					for rem > 0 {
						bx++
						rem--
					}
					r := newPRNG(seed ^ stageSalt ^ (bx * 0x9e3779b97f4a7c15))
					fn(wID, lo, r, hi-lo)
				}
			}(w)
		}
		wg.Wait()
	}

	var muStage1 sync.Mutex
	workerH1 := make([][4][][26]compactHist, workers)
	workerH1S := make([][][26]compactHist, workers)
	workerWB := make([][5]*sectionWorkerBuf, workers) // 0..3 = K1..K4u, 4 = K4s
	for w := 0; w < workers; w++ {
		for si := 0; si < 4; si++ {
			workerH1[w][si] = make([][26]compactHist, len(meta[si]))
			for st := range workerH1[w][si] {
				for l := 0; l < 26; l++ {
					workerH1[w][si][st][l] = newCompactHist(histFlatSize)
				}
			}
			workerWB[w][si] = newSectionWorkerBuf(secNames[si], hasPT[si], includeCounts, panel, len(meta[si]))
		}
		if !isNullP {
			workerH1S[w] = make([][26]compactHist, len(meta[3]))
			for st := range workerH1S[w] {
				for l := 0; l < 26; l++ {
					workerH1S[w][st][l] = newCompactHist(histFlatSize)
				}
			}
			workerWB[w][4] = newSectionWorkerBuf("K4", false, true, panel, len(meta[3]))
		}
	}

	runParallelBlocks(nRef1, 0x1111111111111111, func(wID, _ int, r *prng, nInBlk int) {
		k1p, k1c := make([]int, 63), make([]int, 63)
		k2p, k2c := make([]int, 369), make([]int, 369)
		k3p, k3c := make([]int, 336), make([]int, 336)
		k4u, k4s := make([]int, 97), make([]int, 97)
		wbs := &workerWB[wID]
		wh := &workerH1[wID]

		for d := 0; d < nInBlk; d++ {
			genSculpture(r, k1p, k1c, k2p, k2c, k3p, k3c, k4u, k4s)
			evalSectionOne("K1", k1c, k1p, panel, includeCounts, wbs[0])
			evalSectionOne("K2", k2c, k2p, panel, includeCounts, wbs[1])
			evalSectionOne("K3", k3c, k3p, panel, includeCounts, wbs[2])
			evalSectionOne("K4", k4u, nil, panel, includeCounts, wbs[3])
			for si := 0; si < 4; si++ {
				for st, sm := range meta[si] {
					for l := 0; l < 26; l++ {
						key, ok := encodeStat(sm, wbs[si].vals[st][l])
						wh[si][st][l].add(key, ok)
					}
				}
			}
			if !isNullP {
				evalSectionOne("K4", k4s, nil, panel, true, wbs[4])
				whs := workerH1S[wID]
				for st, sm := range meta[3] {
					if sm.cat == "A" {
						continue
					}
					for l := 0; l < 26; l++ {
						key, ok := encodeStat(sm, wbs[4].vals[st][l])
						whs[st][l].add(key, ok)
					}
				}
			}
		}
	})

	muStage1.Lock()
	for w := 0; w < workers; w++ {
		for si := 0; si < 4; si++ {
			for st := range hists[si] {
				for l := 0; l < 26; l++ {
					hists[si][st][l].merge(&workerH1[w][si][st][l])
				}
			}
		}
		if !isNullP {
			for st := range histsK4Shuf {
				for l := 0; l < 26; l++ {
					histsK4Shuf[st][l].merge(&workerH1S[w][st][l])
				}
			}
		}
	}
	muStage1.Unlock()
	workerH1 = nil
	workerH1S = nil

	// Freeze Stage 1 CDFs.
	var cdfs [4][][26]frozenCDF
	for si := 0; si < 4; si++ {
		cdfs[si] = make([][26]frozenCDF, len(meta[si]))
		for st, sm := range meta[si] {
			for l := 0; l < 26; l++ {
				cdfs[si][st][l] = hists[si][st][l].freeze(nRef1, sm.lower, sm.zeroBase)
				hists[si][st][l] = compactHist{}
			}
		}
	}
	var cdfsK4Shuf [][26]frozenCDF
	if !isNullP {
		cdfsK4Shuf = make([][26]frozenCDF, len(meta[3]))
		for st, sm := range meta[3] {
			if sm.cat == "A" {
				cdfsK4Shuf[st] = cdfs[3][st]
			} else {
				for l := 0; l < 26; l++ {
					cdfsK4Shuf[st][l] = histsK4Shuf[st][l].freeze(nRef1, sm.lower, sm.zeroBase)
					histsK4Shuf[st][l] = compactHist{}
				}
			}
		}
	}

	// Helper: compute rawMin integer rank in [1, nRef1+1] per (menu, letter) for one section draw.
	evalRawMinRanks := func(
		si int,
		vals [][26]float64,
		secCDFs [][26]frozenCDF,
		outRanks [][26]int,
		outBestStat [][26]int,
	) {
		nSt := len(meta[si])
		var stRanks [128][26]int // max stats per section is 114
		for st := 0; st < nSt; st++ {
			sm := meta[si][st]
			for l := 0; l < 26; l++ {
				key, ok := encodeStat(sm, vals[st][l])
				stRanks[st][l] = secCDFs[st][l].tailRank(key, ok)
			}
		}
		for mi := 0; mi < nMenus; mi++ {
			idxs := menuIdx[si][mi]
			if len(idxs) == 0 {
				continue
			}
			for l := 0; l < 26; l++ {
				bestR := nRef1 + 2
				bestSt := idxs[0]
				for _, st := range idxs {
					if r := stRanks[st][l]; r < bestR {
						bestR = r
						bestSt = st
					}
				}
				outRanks[mi][l] = bestR
				if outBestStat != nil {
					outBestStat[mi][l] = bestSt
				}
			}
		}
	}

	// =========================================================================
	// STAGE 2: Build exact within-section calibrated p_cal CDFs across nRef2 draws
	// =========================================================================
	if verbose {
		fmt.Fprintf(os.Stderr, "[%s] Stage 2/3: calibrating within-section min-p (%d draws)...\n", familyTag, nRef2)
	}
	workerH2 := make([][4][][26]compactHist, workers)
	workerH2S := make([][][26]compactHist, workers)
	for w := 0; w < workers; w++ {
		for si := 0; si < 4; si++ {
			workerH2[w][si] = make([][26]compactHist, nMenus)
			for mi := 0; mi < nMenus; mi++ {
				for l := 0; l < 26; l++ {
					workerH2[w][si][mi][l] = newCompactHist(calFlatSize)
				}
			}
		}
		if !isNullP {
			workerH2S[w] = make([][26]compactHist, nMenus)
			for mi := 0; mi < nMenus; mi++ {
				for l := 0; l < 26; l++ {
					workerH2S[w][mi][l] = newCompactHist(calFlatSize)
				}
			}
		}
	}

	runParallelBlocks(nRef2, 0x2222222222222222, func(wID, _ int, r *prng, nInBlk int) {
		k1p, k1c := make([]int, 63), make([]int, 63)
		k2p, k2c := make([]int, 369), make([]int, 369)
		k3p, k3c := make([]int, 336), make([]int, 336)
		k4u, k4s := make([]int, 97), make([]int, 97)
		wbs := &workerWB[wID]
		wh := &workerH2[wID]
		ranks := make([][26]int, nMenus)

		for d := 0; d < nInBlk; d++ {
			genSculpture(r, k1p, k1c, k2p, k2c, k3p, k3c, k4u, k4s)
			evalSectionOne("K1", k1c, k1p, panel, includeCounts, wbs[0])
			evalSectionOne("K2", k2c, k2p, panel, includeCounts, wbs[1])
			evalSectionOne("K3", k3c, k3p, panel, includeCounts, wbs[2])
			evalSectionOne("K4", k4u, nil, panel, includeCounts, wbs[3])
			for si := 0; si < 4; si++ {
				evalRawMinRanks(si, wbs[si].vals, cdfs[si], ranks, nil)
				for mi := 0; mi < nMenus; mi++ {
					if len(menuIdx[si][mi]) == 0 {
						continue
					}
					for l := 0; l < 26; l++ {
						wh[si][mi][l].add(ranks[mi][l], true)
					}
				}
			}
			if !isNullP {
				evalSectionOne("K4", k4s, nil, panel, true, wbs[4])
				// Null G_shuf uses uniform K4 counts for Category A and shuffled K4 for B/C/D.
				for st, sm := range meta[3] {
					if sm.cat == "A" {
						wbs[4].vals[st] = wbs[3].vals[st]
					}
				}
				evalRawMinRanks(3, wbs[4].vals, cdfsK4Shuf, ranks, nil)
				whs := workerH2S[wID]
				for mi := 0; mi < nMenus; mi++ {
					if len(menuIdx[3][mi]) == 0 {
						continue
					}
					for l := 0; l < 26; l++ {
						whs[mi][l].add(ranks[mi][l], true)
					}
				}
			}
		}
	})

	// Merge & freeze Stage 2 p_cal CDFs (lower tail on rawMin rank!).
	var calCDFs [4][][26]frozenCDF
	for si := 0; si < 4; si++ {
		calCDFs[si] = make([][26]frozenCDF, nMenus)
		for mi := 0; mi < nMenus; mi++ {
			for l := 0; l < 26; l++ {
				h := newCompactHist(calFlatSize)
				for w := 0; w < workers; w++ {
					h.merge(&workerH2[w][si][mi][l])
				}
				calCDFs[si][mi][l] = h.freeze(nRef2, true, false)
			}
		}
	}
	var calCDFsK4S [][26]frozenCDF
	if !isNullP {
		calCDFsK4S = make([][26]frozenCDF, nMenus)
		for mi := 0; mi < nMenus; mi++ {
			for l := 0; l < 26; l++ {
				h := newCompactHist(calFlatSize)
				for w := 0; w < workers; w++ {
					h.merge(&workerH2S[w][mi][l])
				}
				calCDFsK4S[mi][l] = h.freeze(nRef2, true, false)
			}
		}
	}
	workerH2 = nil
	workerH2S = nil

	// =========================================================================
	// Define exact composite cross-section modes evaluated on Kryptos + Stage 3
	// =========================================================================
	type compMode struct {
		name     string
		secs     []int // indices into 0..3
		menuID   int   // >= 0 for standard menu; -1 fixed_ABCD_M, -2 fixed_ABCD_S, -3 best24_M, -4 best24_S
		secNames []string
	}
	var cModes []compMode
	addStd := func(mName string, addK13 bool) {
		id, ok := mID[mName]
		if !ok {
			return
		}
		cModes = append(cModes,
			compMode{name: mName + "_all4", secs: []int{0, 1, 2, 3}, menuID: id, secNames: []string{"K1", "K2", "K3", "K4"}},
			compMode{name: mName + "_k123", secs: []int{0, 1, 2}, menuID: id, secNames: []string{"K1", "K2", "K3"}},
		)
		if addK13 {
			cModes = append(cModes, compMode{name: mName + "_k13", secs: []int{0, 2}, menuID: id, secNames: []string{"K1", "K3"}})
		}
	}
	addStd("menu_M_both", true)
	addStd("menu_S_both", false)
	addStd("menu_M_no_ZIG5", false)
	addStd("menu_M_ct", false)
	addStd("menu_S_ct", false)
	addStd("cat_A_only", false)
	addStd("cat_B_full", false)
	addStd("cat_B_neutral", false)
	addStd("cat_C_base", false)
	addStd("cat_D_full", false)
	addStd("cat_D_neutral", false)
	if includeCounts {
		all4N := []string{"K1", "K2", "K3", "K4"}
		cModes = append(cModes,
			compMode{name: "fixed_ABCD_menu_M", secs: []int{0, 1, 2, 3}, menuID: -1, secNames: all4N},
			compMode{name: "fixed_ABCD_menu_S", secs: []int{0, 1, 2, 3}, menuID: -2, secNames: all4N},
			compMode{name: "best24_perm_ABCD_menu_M", secs: []int{0, 1, 2, 3}, menuID: -3, secNames: all4N},
			compMode{name: "best24_perm_ABCD_menu_S", secs: []int{0, 1, 2, 3}, menuID: -4, secNames: all4N},
		)
	}
	nCM := len(cModes)
	catMenuM := map[string]int{}
	catMenuS := map[string]int{}
	if includeCounts {
		catMenuM = map[string]int{"A": mID["cat_A_only"], "B": mID["cat_B_full"], "C": mID["cat_C_full"], "D": mID["cat_D_full"]}
		catMenuS = map[string]int{"A": mID["cat_A_only"], "B": mID["cat_B_neutral"], "C": mID["cat_C_base"], "D": mID["cat_D_neutral"]}
	}

	invRef1 := 1.0 / float64(nRef1+1)
	invRef2 := 1.0 / float64(nRef2+1)
	// Precompute exact -2*ln(r / (nRef+1)) tables to eliminate all math.Log calls in Stage 3.
	neg2LogRef1 := make([]float64, nRef1+2)
	for r := 1; r <= nRef1+1; r++ {
		neg2LogRef1[r] = -2.0 * math.Log(float64(r)*invRef1)
	}
	neg2LogRef2 := make([]float64, nRef2+2)
	for r := 1; r <= nRef2+1; r++ {
		neg2LogRef2[r] = -2.0 * math.Log(float64(r)*invRef2)
	}

	// Score one sculpture (given 4 sections' rawMin ranks & calibrated ranks) into fOut/mpOut/naiveOut [nCM][26].
	scoreModes := func(
		rawRanks [4][][26]int,
		calRanks [4][][26]int,
		fOut, mpOut, nvOut [][26]float64,
	) {
		for ci, cm := range cModes {
			if cm.menuID >= 0 {
				mi := cm.menuID
				for l := 0; l < 26; l++ {
					fs, ns := 0.0, 0.0
					maxCR := 0
					for _, si := range cm.secs {
						cr := calRanks[si][mi][l]
						fs += neg2LogRef2[cr]
						if cr > maxCR {
							maxCR = cr
						}
						ns += neg2LogRef1[rawRanks[si][mi][l]]
					}
					fOut[ci][l] = fs
					mpOut[ci][l] = float64(maxCR) * invRef2
					nvOut[ci][l] = ns
				}
			} else if cm.menuID == -1 || cm.menuID == -2 {
				cmap := catMenuM
				if cm.menuID == -2 {
					cmap = catMenuS
				}
				m0, m1, m2, m3 := cmap["A"], cmap["B"], cmap["C"], cmap["D"]
				for l := 0; l < 26; l++ {
					c0, c1, c2, c3 := calRanks[0][m0][l], calRanks[1][m1][l], calRanks[2][m2][l], calRanks[3][m3][l]
					fOut[ci][l] = neg2LogRef2[c0] + neg2LogRef2[c1] + neg2LogRef2[c2] + neg2LogRef2[c3]
					mx := c0
					if c1 > mx {
						mx = c1
					}
					if c2 > mx {
						mx = c2
					}
					if c3 > mx {
						mx = c3
					}
					mpOut[ci][l] = float64(mx) * invRef2
					nvOut[ci][l] = neg2LogRef1[rawRanks[0][m0][l]] +
						neg2LogRef1[rawRanks[1][m1][l]] +
						neg2LogRef1[rawRanks[2][m2][l]] +
						neg2LogRef1[rawRanks[3][m3][l]]
				}
			} else {
				cmap := catMenuM
				if cm.menuID == -4 {
					cmap = catMenuS
				}
				// Cache the 4x4 category scores per letter to avoid repeated lookups across 24 permutations.
				var mIdx [4]int
				mIdx[0], mIdx[1], mIdx[2], mIdx[3] = cmap["A"], cmap["B"], cmap["C"], cmap["D"]
				for l := 0; l < 26; l++ {
					var cRank [4][4]int
					var cLog [4][4]float64
					for si := 0; si < 4; si++ {
						for catI := 0; catI < 4; catI++ {
							cr := calRanks[si][mIdx[catI]][l]
							cRank[si][catI] = cr
							cLog[si][catI] = neg2LogRef2[cr]
						}
					}
					bestF := -1e9
					bestMP := nRef2 + 2
					for p0 := 0; p0 < 4; p0++ {
						for p1 := 0; p1 < 4; p1++ {
							if p1 == p0 {
								continue
							}
							for p2 := 0; p2 < 4; p2++ {
								if p2 == p0 || p2 == p1 {
									continue
								}
								p3 := 6 - p0 - p1 - p2
								fv := cLog[0][p0] + cLog[1][p1] + cLog[2][p2] + cLog[3][p3]
								if fv > bestF {
									bestF = fv
								}
								mx := cRank[0][p0]
								if cRank[1][p1] > mx {
									mx = cRank[1][p1]
								}
								if cRank[2][p2] > mx {
									mx = cRank[2][p2]
								}
								if cRank[3][p3] > mx {
									mx = cRank[3][p3]
								}
								if mx < bestMP {
									bestMP = mx
								}
							}
						}
					}
					fOut[ci][l] = bestF
					mpOut[ci][l] = float64(bestMP) * invRef2
					nvOut[ci][l] = 0
				}
			}
		}
	}

	// Score observed Kryptos (row 0) under frozen Stage-1 and Stage-2 CDFs!
	evalObserved := func(useShufK4 bool) ([][26]float64, [][26]float64, [][26]float64, [4][][26]float64, [4][][26]float64, [4][][26]string) {
		var rawRanks [4][][26]int
		var calRanks [4][][26]int
		var bestSt [4][][26]int
		var pCals [4][][26]float64
		var pRaws [4][][26]float64
		var winNames [4][][26]string
		obsCT := [4][]int{panel.K1cCodes, panel.K2cCodes, panel.K3cCodes, panel.K4cCodes}
		obsPT := [4][]int{panel.K1pCodes, panel.K2pCodes, panel.K3pCodes, nil}

		for si := 0; si < 4; si++ {
			wb := newSectionWorkerBuf(secNames[si], hasPT[si], includeCounts, panel, len(meta[si]))
			evalSectionOne(secNames[si], obsCT[si], obsPT[si], panel, includeCounts, wb)
			rawRanks[si] = make([][26]int, nMenus)
			calRanks[si] = make([][26]int, nMenus)
			bestSt[si] = make([][26]int, nMenus)
			pCals[si] = make([][26]float64, nMenus)
			pRaws[si] = make([][26]float64, nMenus)
			winNames[si] = make([][26]string, nMenus)

			sc := cdfs[si]
			cc := calCDFs[si]
			if si == 3 && useShufK4 {
				sc = cdfsK4Shuf
				cc = calCDFsK4S
			}
			evalRawMinRanks(si, wb.vals, sc, rawRanks[si], bestSt[si])
			for mi := 0; mi < nMenus; mi++ {
				if len(menuIdx[si][mi]) == 0 {
					continue
				}
				for l := 0; l < 26; l++ {
					rk := rawRanks[si][mi][l]
					cr := cc[mi][l].tailRank(rk, true)
					calRanks[si][mi][l] = cr
					pRaws[si][mi][l] = float64(rk) * invRef1
					pCals[si][mi][l] = float64(cr) * invRef2
					winNames[si][mi][l] = meta[si][bestSt[si][mi][l]].name
				}
			}
		}
		fO := make([][26]float64, nCM)
		mpO := make([][26]float64, nCM)
		nvO := make([][26]float64, nCM)
		scoreModes(rawRanks, calRanks, fO, mpO, nvO)
		return fO, mpO, nvO, pCals, pRaws, winNames
	}

	obsF, obsMP, obsNV, obsPCal, obsPRaw, obsWin := evalObserved(false)
	var obsFS, obsMPS, obsNVS [][26]float64
	var obsPCalS, obsPRawS [4][][26]float64
	var obsWinS [4][][26]string
	if !isNullP {
		obsFS, obsMPS, obsNVS, obsPCalS, obsPRawS, obsWinS = evalObserved(true)
	}

	// =========================================================================
	// STAGE 3: Stream nEval (e.g. 1,000,000) completely independent sculptures!
	// =========================================================================
	if verbose {
		fmt.Fprintf(os.Stderr, "[%s] Stage 3/3: streaming %d independent sculptures (%d workers)...\n", familyTag, nEval, workers)
	}

	type hitAccum struct {
		fSingle  [][26]int
		fAny     [][26]int
		mpSingle [][26]int
		mpAny    [][26]int
		nvSingle [][26]int
		nvAny    [][26]int
		absW     int
		absC     int
		absO     int
		totAbs   int
		ge3      int
	}
	newHitAccum := func() hitAccum {
		return hitAccum{
			fSingle:  make([][26]int, nCM),
			fAny:     make([][26]int, nCM),
			mpSingle: make([][26]int, nCM),
			mpAny:    make([][26]int, nCM),
			nvSingle: make([][26]int, nCM),
			nvAny:    make([][26]int, nCM),
		}
	}
	wAcc := make([]hitAccum, workers)
	wAccS := make([]hitAccum, workers)
	for w := 0; w < workers; w++ {
		wAcc[w] = newHitAccum()
		if !isNullP {
			wAccS[w] = newHitAccum()
		}
	}

	// Deterministic strided subsample (independent of --workers) for NullExamples and null-best quantiles.
	const targetSamples = 5000
	stride := nEval / targetSamples
	if stride < 1 {
		stride = 1
	}
	nSample := (nEval + stride - 1) / stride

	var storySamples []NullStory
	if !isNullP {
		storySamples = make([]NullStory, nSample)
	}
	bestFSamp := make([][]float64, nCM)
	bestMPSamp := make([][]float64, nCM)
	bestNVSamp := make([][]float64, nCM)
	var bestFSampS, bestMPSampS, bestNVSampS [][]float64
	if !isNullP {
		bestFSampS = make([][]float64, nCM)
		bestMPSampS = make([][]float64, nCM)
		bestNVSampS = make([][]float64, nCM)
	}
	for ci := 0; ci < nCM; ci++ {
		bestFSamp[ci] = make([]float64, nSample)
		bestMPSamp[ci] = make([]float64, nSample)
		bestNVSamp[ci] = make([]float64, nSample)
		if !isNullP {
			bestFSampS[ci] = make([]float64, nSample)
			bestMPSampS[ci] = make([]float64, nSample)
			bestNVSampS[ci] = make([]float64, nSample)
		}
	}

	menuMAll4Idx := -1
	for ci, cm := range cModes {
		if cm.name == "menu_M_both_all4" {
			menuMAll4Idx = ci
			break
		}
	}
	menuMID := mID["menu_M_both"]

	var progMu sync.Mutex
	doneDraws := 0
	nextReportPct := 10

	runParallelBlocks(nEval, 0x3333333333333333, func(wID, lo int, r *prng, nInBlk int) {
		k1p, k1c := make([]int, 63), make([]int, 63)
		k2p, k2c := make([]int, 369), make([]int, 369)
		k3p, k3c := make([]int, 336), make([]int, 336)
		k4u, k4s := make([]int, 97), make([]int, 97)
		wbs := &workerWB[wID]

		var rawRanks [4][][26]int
		var calRanks [4][][26]int
		var bestSt [4][][26]int
		for si := 0; si < 4; si++ {
			rawRanks[si] = make([][26]int, nMenus)
			calRanks[si] = make([][26]int, nMenus)
			bestSt[si] = make([][26]int, nMenus)
		}
		rawRanksK4S := make([][26]int, nMenus)
		calRanksK4S := make([][26]int, nMenus)

		fBuf := make([][26]float64, nCM)
		mpBuf := make([][26]float64, nCM)
		nvBuf := make([][26]float64, nCM)
		acc := &wAcc[wID]
		var accS *hitAccum
		if !isNullP {
			accS = &wAccS[wID]
		}

		updateHits := func(a *hitAccum, oF, oMP, oNV [][26]float64, sIdx int, bF, bMP, bNV [][]float64) {
			for ci := 0; ci < nCM; ci++ {
				maxF := fBuf[ci][0]
				minMP := mpBuf[ci][0]
				maxNV := nvBuf[ci][0]
				for l := 1; l < 26; l++ {
					if fBuf[ci][l] > maxF {
						maxF = fBuf[ci][l]
					}
					if mpBuf[ci][l] < minMP {
						minMP = mpBuf[ci][l]
					}
					if nvBuf[ci][l] > maxNV {
						maxNV = nvBuf[ci][l]
					}
				}
				if sIdx >= 0 {
					bF[ci][sIdx] = maxF
					bMP[ci][sIdx] = minMP
					bNV[ci][sIdx] = maxNV
				}
				for l := 0; l < 26; l++ {
					if fBuf[ci][l] >= oF[ci][l] {
						a.fSingle[ci][l]++
					}
					if maxF >= oF[ci][l] {
						a.fAny[ci][l]++
					}
					if mpBuf[ci][l] <= oMP[ci][l] {
						a.mpSingle[ci][l]++
					}
					if minMP <= oMP[ci][l] {
						a.mpAny[ci][l]++
					}
					if nvBuf[ci][l] >= oNV[ci][l] {
						a.nvSingle[ci][l]++
					}
					if maxNV >= oNV[ci][l] {
						a.nvAny[ci][l]++
					}
				}
			}
		}

		for d := 0; d < nInBlk; d++ {
			globalIdx := lo + d
			sIdx := -1
			if globalIdx%stride == 0 {
				sIdx = globalIdx / stride
			}
			captureThis := !isNullP && menuMAll4Idx >= 0 && sIdx >= 0

			genSculpture(r, k1p, k1c, k2p, k2c, k3p, k3c, k4u, k4s)

			if !isNullP {
				var cnt1 [26]int
				for _, v := range k1c {
					cnt1[v]++
				}
				if cnt1[int('W'-'A')] == 0 {
					acc.absW++
				}
				if cnt1[int('C'-'A')] == 0 {
					acc.absC++
				}
				if cnt1[int('O'-'A')] == 0 {
					acc.absO++
				}
				nm := 0
				for l := 0; l < 26; l++ {
					if cnt1[l] == 0 {
						nm++
					}
				}
				acc.totAbs += nm
				if nm >= 3 {
					acc.ge3++
				}
			}

			evalSectionOne("K1", k1c, k1p, panel, includeCounts, wbs[0])
			evalSectionOne("K2", k2c, k2p, panel, includeCounts, wbs[1])
			evalSectionOne("K3", k3c, k3p, panel, includeCounts, wbs[2])
			evalSectionOne("K4", k4u, nil, panel, includeCounts, wbs[3])

			for si := 0; si < 4; si++ {
				var bs [][26]int
				if captureThis {
					bs = bestSt[si]
				}
				evalRawMinRanks(si, wbs[si].vals, cdfs[si], rawRanks[si], bs)
				for mi := 0; mi < nMenus; mi++ {
					if len(menuIdx[si][mi]) == 0 {
						continue
					}
					for l := 0; l < 26; l++ {
						calRanks[si][mi][l] = calCDFs[si][mi][l].tailRank(rawRanks[si][mi][l], true)
					}
				}
			}

			scoreModes(rawRanks, calRanks, fBuf, mpBuf, nvBuf)
			updateHits(acc, obsF, obsMP, obsNV, sIdx, bestFSamp, bestMPSamp, bestNVSamp)

			if captureThis {
				bestL, bestV := 0, fBuf[menuMAll4Idx][0]
				for l := 1; l < 26; l++ {
					if fBuf[menuMAll4Idx][l] > bestV {
						bestV, bestL = fBuf[menuMAll4Idx][l], l
					}
				}
				secs := make(map[string]string, 4)
				for si, sname := range secNames {
					stIdx := bestSt[si][menuMID][bestL]
					pr := float64(rawRanks[si][menuMID][bestL]) * invRef1
					pc := float64(calRanks[si][menuMID][bestL]) * invRef2
					secs[sname] = fmt.Sprintf("%s (%.5f->%.4f)", meta[si][stIdx].name, pr, pc)
				}
				storySamples[sIdx] = NullStory{
					Letter:      AZ[bestL : bestL+1],
					FisherCal:   bestV,
					FisherNaive: nvBuf[menuMAll4Idx][bestL],
					MaxPCal:     mpBuf[menuMAll4Idx][bestL],
					Sections:    secs,
				}
			}

			if !isNullP {
				evalSectionOne("K4", k4s, nil, panel, true, wbs[4])
				// Null G_shuf uses uniform K4 counts for Category A and shuffled K4 for B/C/D.
				for st, sm := range meta[3] {
					if sm.cat == "A" {
						wbs[4].vals[st] = wbs[3].vals[st]
					}
				}
				evalRawMinRanks(3, wbs[4].vals, cdfsK4Shuf, rawRanksK4S, nil)
				for mi := 0; mi < nMenus; mi++ {
					if len(menuIdx[3][mi]) == 0 {
						continue
					}
					for l := 0; l < 26; l++ {
						calRanksK4S[mi][l] = calCDFsK4S[mi][l].tailRank(rawRanksK4S[mi][l], true)
					}
				}
				savedR, savedC := rawRanks[3], calRanks[3]
				rawRanks[3], calRanks[3] = rawRanksK4S, calRanksK4S
				scoreModes(rawRanks, calRanks, fBuf, mpBuf, nvBuf)
				updateHits(accS, obsFS, obsMPS, obsNVS, sIdx, bestFSampS, bestMPSampS, bestNVSampS)
				rawRanks[3], calRanks[3] = savedR, savedC
			}
		}

		if verbose {
			progMu.Lock()
			doneDraws += nInBlk
			pct := (doneDraws * 100) / nEval
			if pct >= nextReportPct {
				for nextReportPct <= pct {
					nextReportPct += 10
				}
				fmt.Fprintf(os.Stderr, "[%s] Stage 3/3 progress: %d%% (%d / %d)\n", familyTag, pct, doneDraws, nEval)
			}
			progMu.Unlock()
		}
	})

	// Build ModeSummary maps from merged hit counters.
	finalizeModes := func(
		accs []hitAccum,
		oF, oMP, oNV [][26]float64,
		oPCal, oPRaw [4][][26]float64,
		oWin [4][][26]string,
		bF, bMP, bNV [][]float64,
	) map[string]ModeSummary {
		out := make(map[string]ModeSummary, nCM)
		denom := float64(nEval + 1)

		buildMetric := func(obs [26]float64, getSingle, getAny func(w, l int) int, samp []float64, higherBetter bool) MetricSummary {
			var ms MetricSummary
			ms.Obs = obs
			for l := 0; l < 26; l++ {
				hs, ha := 1, 1 // +1 for observed Kryptos (exact exchangeable p)
				for w := 0; w < workers; w++ {
					hs += getSingle(w, l)
					ha += getAny(w, l)
				}
				ms.PSingle[l] = float64(hs) / denom
				ms.FWER26[l] = float64(ha) / denom
			}
			ord := make([]int, 26)
			for i := range ord {
				ord[i] = i
			}
			sort.SliceStable(ord, func(i, j int) bool {
				if higherBetter {
					return obs[ord[i]] > obs[ord[j]]
				}
				return obs[ord[i]] < obs[ord[j]]
			})
			for idx, l := range ord {
				ms.Rank[l] = idx + 1
			}
			if len(samp) > 0 {
				cp := make([]float64, len(samp))
				copy(cp, samp)
				sort.Float64s(cp)
				ms.NullBestMedian = cp[len(cp)/2]
				if higherBetter {
					ms.NullBestQ95 = cp[(95*(len(cp)-1))/100]
				} else {
					ms.NullBestQ95 = cp[(5*(len(cp)-1))/100]
				}
			}
			return ms
		}

		for ci, cm := range cModes {
			ms := ModeSummary{
				Name:     cm.name,
				Sections: cm.secNames,
				Fisher: buildMetric(
					oF[ci],
					func(w, l int) int { return accs[w].fSingle[ci][l] },
					func(w, l int) int { return accs[w].fAny[ci][l] },
					bF[ci],
					true,
				),
				MaxP: buildMetric(
					oMP[ci],
					func(w, l int) int { return accs[w].mpSingle[ci][l] },
					func(w, l int) int { return accs[w].mpAny[ci][l] },
					bMP[ci],
					false,
				),
				NaiveFisher: buildMetric(
					oNV[ci],
					func(w, l int) int { return accs[w].nvSingle[ci][l] },
					func(w, l int) int { return accs[w].nvAny[ci][l] },
					bNV[ci],
					true,
				),
			}
			if cm.menuID >= 0 {
				mi := cm.menuID
				ms.SectionPCal = make(map[string][26]float64, len(cm.secs))
				ms.SectionRawMin = make(map[string][26]float64, len(cm.secs))
				ms.SectionWinner = make(map[string][26]string, len(cm.secs))
				ms.SectionNStats = make(map[string]int, len(cm.secs))
				for idx, si := range cm.secs {
					sn := cm.secNames[idx]
					ms.SectionPCal[sn] = oPCal[si][mi]
					ms.SectionRawMin[sn] = oPRaw[si][mi]
					ms.SectionWinner[sn] = oWin[si][mi]
					ms.SectionNStats[sn] = len(menuIdx[si][mi])
				}
			} else if cm.menuID == -1 || cm.menuID == -2 {
				cmap := catMenuM
				if cm.menuID == -2 {
					cmap = catMenuS
				}
				cats := [4]string{"A", "B", "C", "D"}
				ms.SectionPCal = make(map[string][26]float64, 4)
				ms.SectionRawMin = make(map[string][26]float64, 4)
				ms.SectionWinner = make(map[string][26]string, 4)
				ms.SectionNStats = make(map[string]int, 4)
				for si := 0; si < 4; si++ {
					sn := cm.secNames[si]
					mi := cmap[cats[si]]
					ms.SectionPCal[sn] = oPCal[si][mi]
					ms.SectionRawMin[sn] = oPRaw[si][mi]
					ms.SectionWinner[sn] = oWin[si][mi]
					ms.SectionNStats[sn] = len(menuIdx[si][mi])
				}
			}
			out[cm.name] = ms
		}
		return out
	}

	var k1Abs K1AbsenceSummary
	if !isNullP {
		aw, ac, ao, ta, g3 := 0, 0, 0, 0, 0
		for w := 0; w < workers; w++ {
			aw += wAcc[w].absW
			ac += wAcc[w].absC
			ao += wAcc[w].absO
			ta += wAcc[w].totAbs
			g3 += wAcc[w].ge3
		}
		k1Abs = K1AbsenceSummary{
			PZeroW:        float64(aw) / float64(nEval),
			PZeroC:        float64(ac) / float64(nEval),
			PZeroO:        float64(ao) / float64(nEval),
			MeanAbsent:    float64(ta) / float64(nEval),
			PAtLeastThree: float64(g3) / float64(nEval),
		}
	}

	var examples []NullStory
	if len(storySamples) >= 20 {
		sort.SliceStable(storySamples, func(i, j int) bool { return storySamples[i].FisherCal < storySamples[j].FisherCal })
		for _, pct := range []int{50, 90, 95, 99} {
			idx := (pct * (len(storySamples) - 1)) / 100
			st := storySamples[idx]
			st.Percentile = pct
			examples = append(examples, st)
		}
	}

	res := streamOutput{
		modesPrimary: finalizeModes(wAcc, obsF, obsMP, obsNV, obsPCal, obsPRaw, obsWin, bestFSamp, bestMPSamp, bestNVSamp),
		k1Abs:        k1Abs,
		nullExamples: examples,
		refDraws:     nRef1,
	}
	if !isNullP {
		res.modesShuf = finalizeModes(wAccS, obsFS, obsMPS, obsNVS, obsPCalS, obsPRawS, obsWinS, bestFSampS, bestMPSampS, bestNVSampS)
	}
	return res
}
