package alphabet

import (
	"fmt"
	"math"
	"runtime"
	"sort"
	"strings"
	"sync"
)

// Config controls the 26-letter audit run.
type Config struct {
	Draws       int    // number of synthetic sculptures (Null G) and permutations (Null P)
	Seed        uint64 // deterministic PRNG seed (0 = cryptographic random seed)
	Workers     int    // parallel worker goroutines (<= 0 defaults to runtime.NumCPU())
	CorpusPath  string // optional path to plain text corpus or corpus_v2 dir (empty = built-in English bigram model)
	IncludeP    bool   // also run Null P count-conditioned permutations
	ForceStream bool   // force the O(1)-memory 3-stage streaming engine even when Draws <= StreamingThreshold
	Verbose     bool   // emit stage progress updates to stderr in streaming mode
}

// DefaultConfig returns the standard reproducible configuration.
func DefaultConfig() Config {
	return Config{
		Draws:    5000,
		Seed:     20261129,
		Workers:  runtime.NumCPU(),
		IncludeP: true,
	}
}

type statEntry struct {
	name    string
	cat     string // "A", "B", "C", "D"
	layer   string // "CT", "PT"
	neutral bool
	p       [][26]float64 // [M][26] empirical p-values
}

type calResult struct {
	rawMin      [][26]float64
	pCal        [][26]float64
	bestStatObs [26]string
	bestRawObs  [26]float64
	nStats      int
}

// MetricSummary holds exact observed score, single-letter p, 26-letter FWER, and rank for all 26 letters.
type MetricSummary struct {
	Obs            [26]float64 `json:"obs"`
	PSingle        [26]float64 `json:"p_single"`
	FWER26         [26]float64 `json:"fwer26"`
	Rank           [26]int     `json:"rank"`
	NullBestMedian float64     `json:"null_best_median"`
	NullBestQ95    float64     `json:"null_best_q95"`
}

// ModeSummary holds Fisher, Max-p, and per-section calibrated winners for one test mode.
type ModeSummary struct {
	Name           string              `json:"name"`
	Sections       []string            `json:"sections"`
	Fisher         MetricSummary       `json:"fisher"`
	MaxP           MetricSummary       `json:"maxp"`
	NaiveFisher    MetricSummary       `json:"naive_fisher"`
	SectionPCal    map[string][26]float64 `json:"section_p_cal"`
	SectionRawMin  map[string][26]float64 `json:"section_raw_min"`
	SectionWinner  map[string][26]string  `json:"section_winner"`
	SectionNStats  map[string]int         `json:"section_n_stats"`
}

// NullStory captures the winning #1 letter's 4-section story in a pure null sculpture.
type NullStory struct {
	Percentile  int               `json:"percentile"`
	Letter      string            `json:"letter"`
	FisherCal   float64           `json:"fisher4_cal"`
	FisherNaive float64           `json:"fisher4_naive"`
	MaxPCal     float64           `json:"maxp4_cal"`
	Sections    map[string]string `json:"sections"`
}

// K1AbsenceSummary reports empirical absence probabilities in K1c under PALIMPSEST.
type K1AbsenceSummary struct {
	PZeroW        float64 `json:"p_zero_W"`
	PZeroC        float64 `json:"p_zero_C"`
	PZeroO        float64 `json:"p_zero_O"`
	MeanAbsent    float64 `json:"mean_absent"`
	PAtLeastThree float64 `json:"p_at_least_3_absent"`
}

// Report holds the complete audit results for printing or JSON export.
type Report struct {
	Draws        int                    `json:"draws"`
	RefDraws     int                    `json:"ref_draws_per_stage,omitempty"`
	Engine       string                 `json:"engine"`
	Seed         uint64                 `json:"seed"`
	Corpus       string                 `json:"corpus"`
	K1Absence    K1AbsenceSummary       `json:"k1_palimpsest_absence"`
	NullGUnif    map[string]ModeSummary `json:"null_g_unif"`
	NullGShuf    map[string]ModeSummary `json:"null_g_shuf"`
	NullP        map[string]ModeSummary `json:"null_p,omitempty"`
	NullExamples []NullStory            `json:"null_sculpture_examples"`
	Slips        []SlipRecord           `json:"module_e_slips"`
}

func computeCatC(
	seqs [][]int,
	adjQ []int,
	margin []int,
	k4Cribs []int,
	k4Abut []int,
) map[string][][26]float64 {
	M := len(seqs)
	n := len(seqs[0])
	nan := math.NaN()

	endArr := make([][26]float64, M)
	ctrArr := make([][26]float64, M)
	medArr := make([][26]float64, M)

	var adjArr, margArr, avoidArr, abutArr [][26]float64
	if len(adjQ) > 0 {
		adjArr = make([][26]float64, M)
	}
	if len(margin) > 0 {
		margArr = make([][26]float64, M)
	}
	if len(k4Cribs) > 0 {
		avoidArr = make([][26]float64, M)
	}
	if len(k4Abut) > 0 {
		abutArr = make([][26]float64, M)
	}

	for b := 0; b < M; b++ {
		s := seqs[b]
		var cnt [26]int
		for _, v := range s {
			cnt[v]++
		}
		endArr[b][s[0]] += 1.0
		endArr[b][s[n-1]] += 1.0

		if n%2 == 1 {
			mid := n / 2
			ml := s[mid]
			ctrArr[b][ml] = 1.0
			if cnt[ml] >= 3 && cnt[ml]%2 == 1 {
				left := 0
				for i := 0; i < mid; i++ {
					if s[i] == ml {
						left++
					}
				}
				if left == (cnt[ml]-1)/2 {
					medArr[b][ml] = 1.0
				}
			}
		} else {
			for _, mid := range []int{n/2 - 1, n / 2} {
				ml := s[mid]
				ctrArr[b][ml] += 1.0
				if cnt[ml] >= 3 && cnt[ml]%2 == 1 {
					left := 0
					for i := 0; i < mid; i++ {
						if s[i] == ml {
							left++
						}
					}
					if left == (cnt[ml]-1)/2 {
						medArr[b][ml] = 1.0
					}
				}
			}
		}

		for _, idx := range adjQ {
			adjArr[b][s[idx]] += 1.0
		}
		for _, idx := range margin {
			margArr[b][s[idx]] += 1.0
		}
		if len(k4Cribs) > 0 {
			var inCrib [26]int
			for _, idx := range k4Cribs {
				inCrib[s[idx]]++
			}
			for l := 0; l < 26; l++ {
				if cnt[l] >= 1 && inCrib[l] == 0 {
					avoidArr[b][l] = float64(cnt[l])
				}
			}
		}
		for _, idx := range k4Abut {
			abutArr[b][s[idx]] += 1.0
		}

		for l := 0; l < 26; l++ {
			if cnt[l] == 0 {
				endArr[b][l] = nan
				ctrArr[b][l] = nan
				if adjArr != nil {
					adjArr[b][l] = nan
				}
				if margArr != nil {
					margArr[b][l] = nan
				}
				if abutArr != nil {
					abutArr[b][l] = nan
				}
			}
		}
	}

	out := map[string][][26]float64{
		"C_END":     endArr,
		"C_CENTER":  ctrArr,
		"C_MED_CTR": medArr,
	}
	if adjArr != nil {
		out["C_ADJ_Q"] = adjArr
	}
	if margArr != nil {
		out["C_MARGIN"] = margArr
	}
	if avoidArr != nil {
		out["C_CRIB_AVOID"] = avoidArr
	}
	if abutArr != nil {
		out["C_CRIB_ABUT"] = abutArr
	}
	return out
}

func evalGridBatchParallel(
	seqs [][]int,
	tpl *GridTemplate,
	constW int,
	workers int,
) [NumGridStats][][26]float64 {
	M := len(seqs)
	var res [NumGridStats][][26]float64
	for s := 0; s < NumGridStats; s++ {
		res[s] = make([][26]float64, M)
	}
	if workers < 1 {
		workers = 1
	}
	if workers > M {
		workers = M
	}
	var wg sync.WaitGroup
	chunk := (M + workers - 1) / workers
	for w := 0; w < workers; w++ {
		lo := w * chunk
		hi := lo + chunk
		if hi > M {
			hi = M
		}
		if lo >= hi {
			break
		}
		wg.Add(1)
		go func(lo, hi int) {
			defer wg.Done()
			var sc gridScratch
			var out [26][NumGridStats]float64
			var buf []int
			var R, C int
			if tpl != nil {
				R, C = tpl.Rows, tpl.Cols
				buf = make([]int, R*C)
			} else {
				C = constW
				R = (len(seqs[0]) + C - 1) / C
				buf = make([]int, R*C)
			}
			for b := lo; b < hi; b++ {
				if tpl != nil {
					FillEngravedGrid(seqs[b], *tpl, buf)
				} else {
					FillConstGrid(seqs[b], C, buf)
				}
				computeGridStats(buf, R, C, &sc, &out)
				for s := 0; s < NumGridStats; s++ {
					for l := 0; l < 26; l++ {
						res[s][b][l] = out[l][s]
					}
				}
			}
		}(lo, hi)
	}
	wg.Wait()
	return res
}

func evalSeqBatchParallel(seqs [][]int, workers int) [NumSeqStats][][26]float64 {
	M := len(seqs)
	var res [NumSeqStats][][26]float64
	for s := 0; s < NumSeqStats; s++ {
		res[s] = make([][26]float64, M)
	}
	if workers < 1 {
		workers = 1
	}
	if workers > M {
		workers = M
	}
	var wg sync.WaitGroup
	chunk := (M + workers - 1) / workers
	for w := 0; w < workers; w++ {
		lo := w * chunk
		hi := lo + chunk
		if hi > M {
			hi = M
		}
		if lo >= hi {
			break
		}
		wg.Add(1)
		go func(lo, hi int) {
			defer wg.Done()
			var sc seqScratch
			var out [26][NumSeqStats]float64
			for b := lo; b < hi; b++ {
				computeSeqStats(seqs[b], &sc, &out)
				for s := 0; s < NumSeqStats; s++ {
					for l := 0; l < 26; l++ {
						res[s][b][l] = out[l][s]
					}
				}
			}
		}(lo, hi)
	}
	wg.Wait()
	return res
}

func evaluateSection(
	sec string,
	seqCT [][]int,
	seqPT [][]int,
	p Panel,
	includeCounts bool,
	workers int,
) []statEntry {
	M := len(seqCT)
	var entries []statEntry

	addUpper := func(name, cat, layer string, neutral, zeroBase bool, vals [][26]float64) {
		entries = append(entries, statEntry{
			name:    name,
			cat:     cat,
			layer:   layer,
			neutral: neutral,
			p:       upperTailPvals(vals, zeroBase),
		})
	}
	addLower := func(name, cat, layer string, neutral bool, vals [][26]float64) {
		entries = append(entries, statEntry{
			name:    name,
			cat:     cat,
			layer:   layer,
			neutral: neutral,
			p:       lowerTailPvals(vals),
		})
	}

	if includeCounts {
		cntCT := make([][26]float64, M)
		for b := 0; b < M; b++ {
			for _, v := range seqCT[b] {
				cntCT[b][v] += 1.0
			}
		}
		addLower(sec+"c:A_LOW", "A", "CT", true, cntCT)
		addUpper(sec+"c:A_HIGH", "A", "CT", true, false, cntCT)

		if seqPT != nil && sec != "K3" {
			cntPT := make([][26]float64, M)
			for b := 0; b < M; b++ {
				for _, v := range seqPT[b] {
					cntPT[b][v] += 1.0
				}
			}
			addLower(sec+"p:A_LOW", "A", "PT", true, cntPT)
			addUpper(sec+"p:A_HIGH", "A", "PT", true, false, cntPT)
		}
	}

	// Category B: 2D grids
	tpl := p.Templates[sec]
	gCT := evalGridBatchParallel(seqCT, &tpl, 0, workers)
	for si := 0; si < NumGridStats; si++ {
		addUpper(sec+"c_eng:"+GridStatNames[si], "B", "CT", GridStatNeutral[si], GridStatZeroBase[si], gCT[si])
	}
	if seqPT != nil {
		switch sec {
		case "K1", "K2":
			gPT := evalGridBatchParallel(seqPT, &tpl, 0, workers)
			for si := 0; si < NumGridStats; si++ {
				addUpper(sec+"p_eng:"+GridStatNames[si], "B", "PT", GridStatNeutral[si], GridStatZeroBase[si], gPT[si])
			}
		case "K3":
			for _, w := range []int{8, 14, 24, 31, 42} {
				gPT := evalGridBatchParallel(seqPT, nil, w, workers)
				tag := fmt.Sprintf("K3p_w%d:", w)
				for si := 0; si < NumGridStats; si++ {
					addUpper(tag+GridStatNames[si], "B", "PT", GridStatNeutral[si], GridStatZeroBase[si], gPT[si])
				}
			}
		}
	}

	// Category C: Boundaries & Landmarks
	adjCT := p.AdjQ[sec]
	if adjCT == nil {
		adjCT = p.AdjQ[sec+"c"]
	}
	var cribs, abut []int
	if sec == "K4" {
		cribs = p.K4CribIdx
		abut = p.K4CribAbutIdx
	}
	cCT := computeCatC(seqCT, adjCT, tpl.MarginIdx, cribs, abut)
	cNames := make([]string, 0, len(cCT))
	for k := range cCT {
		cNames = append(cNames, k)
	}
	sort.Strings(cNames)
	for _, cname := range cNames {
		neutral := cname != "C_CRIB_AVOID" && cname != "C_CRIB_ABUT"
		addUpper(sec+"c:"+cname, "C", "CT", neutral, true, cCT[cname])
	}
	if seqPT != nil {
		var adjPT, margPT []int
		if sec == "K1" || sec == "K2" {
			adjPT = p.AdjQ[sec]
			margPT = tpl.MarginIdx
		}
		cPT := computeCatC(seqPT, adjPT, margPT, nil, nil)
		cNamesPT := make([]string, 0, len(cPT))
		for k := range cPT {
			cNamesPT = append(cNamesPT, k)
		}
		sort.Strings(cNamesPT)
		for _, cname := range cNamesPT {
			addUpper(sec+"p:"+cname, "C", "PT", true, true, cPT[cname])
		}
	}

	// Category D: 1D spacing, symmetry, width-blind SYMW, partitioning
	dCT := evalSeqBatchParallel(seqCT, workers)
	for si := 0; si < NumSeqStats; si++ {
		addUpper(sec+"c:"+SeqStatNames[si], "D", "CT", SeqStatNeutral[si], SeqStatZeroBase[si], dCT[si])
	}
	if seqPT != nil {
		dPT := evalSeqBatchParallel(seqPT, workers)
		for si := 0; si < NumSeqStats; si++ {
			addUpper(sec+"p:"+SeqStatNames[si], "D", "PT", SeqStatNeutral[si], SeqStatZeroBase[si], dPT[si])
		}
	}

	sort.Slice(entries, func(i, j int) bool { return entries[i].name < entries[j].name })
	return entries
}

func filterEntries(
	entries []statEntry,
	cat string,
	layer string,
	neutralOnly bool,
	excludeSuffix string,
) []statEntry {
	var out []statEntry
	for _, e := range entries {
		if cat != "" && e.cat != cat {
			continue
		}
		if layer != "" && e.layer != layer {
			continue
		}
		if neutralOnly && !e.neutral {
			continue
		}
		if excludeSuffix != "" && strings.HasSuffix(e.name, excludeSuffix) {
			continue
		}
		out = append(out, e)
	}
	return out
}

func calibrateMinP(entries []statEntry) calResult {
	M := len(entries[0].p)
	rawMin := make([][26]float64, M)
	var bestIdx [26]int
	for b := 0; b < M; b++ {
		for l := 0; l < 26; l++ {
			rawMin[b][l] = 2.0
		}
	}
	for si, e := range entries {
		for b := 0; b < M; b++ {
			for l := 0; l < 26; l++ {
				if e.p[b][l] < rawMin[b][l] {
					rawMin[b][l] = e.p[b][l]
					if b == 0 {
						bestIdx[l] = si
					}
				}
			}
		}
	}
	pCal := lowerTailPvals(rawMin)
	var bestStat [26]string
	for l := 0; l < 26; l++ {
		bestStat[l] = entries[bestIdx[l]].name
	}
	return calResult{
		rawMin:      rawMin,
		pCal:        pCal,
		bestStatObs: bestStat,
		bestRawObs:  rawMin[0],
		nStats:      len(entries),
	}
}

func summarizeMetric(arr [][26]float64, higherBetter bool) MetricSummary {
	M := len(arr)
	mf := float64(M)
	var ms MetricSummary
	rowBest := make([]float64, M)

	for b := 0; b < M; b++ {
		best := arr[b][0]
		for l := 1; l < 26; l++ {
			if (higherBetter && arr[b][l] > best) || (!higherBetter && arr[b][l] < best) {
				best = arr[b][l]
			}
		}
		rowBest[b] = best
	}

	for l := 0; l < 26; l++ {
		v0 := arr[0][l]
		ms.Obs[l] = v0
		hitsSingle := 0
		hitsAny := 0
		for b := 0; b < M; b++ {
			if higherBetter {
				if arr[b][l] >= v0 {
					hitsSingle++
				}
				if rowBest[b] >= v0 {
					hitsAny++
				}
			} else {
				if arr[b][l] <= v0 {
					hitsSingle++
				}
				if rowBest[b] <= v0 {
					hitsAny++
				}
			}
		}
		ms.PSingle[l] = float64(hitsSingle) / mf
		ms.FWER26[l] = float64(hitsAny) / mf
	}

	order := make([]int, 26)
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(i, j int) bool {
		if higherBetter {
			return ms.Obs[order[i]] > ms.Obs[order[j]]
		}
		return ms.Obs[order[i]] < ms.Obs[order[j]]
	})
	for idx, l := range order {
		ms.Rank[l] = idx + 1
	}

	nullBest := make([]float64, M-1)
	copy(nullBest, rowBest[1:])
	sort.Float64s(nullBest)
	if len(nullBest) > 0 {
		ms.NullBestMedian = nullBest[len(nullBest)/2]
		if higherBetter {
			ms.NullBestQ95 = nullBest[(95*(len(nullBest)-1))/100]
		} else {
			ms.NullBestQ95 = nullBest[(5*(len(nullBest)-1))/100]
		}
	}
	return ms
}

func combineSections(name string, cals map[string]calResult, secs []string) (ModeSummary, [][26]float64, [][26]float64) {
	M := len(cals[secs[0]].pCal)
	fisher := make([][26]float64, M)
	maxp := make([][26]float64, M)
	naive := make([][26]float64, M)

	for b := 0; b < M; b++ {
		for l := 0; l < 26; l++ {
			fSum, nSum, mp := 0.0, 0.0, 0.0
			for _, s := range secs {
				pc := cals[s].pCal[b][l]
				if pc < 1e-12 {
					pc = 1e-12
				}
				fSum += -2.0 * math.Log(pc)
				if pc > mp {
					mp = pc
				}
				pr := cals[s].rawMin[b][l]
				if pr < 1e-12 {
					pr = 1e-12
				}
				nSum += -2.0 * math.Log(pr)
			}
			fisher[b][l] = fSum
			maxp[b][l] = mp
			naive[b][l] = nSum
		}
	}

	secPCal := make(map[string][26]float64, len(secs))
	secRaw := make(map[string][26]float64, len(secs))
	secWin := make(map[string][26]string, len(secs))
	secN := make(map[string]int, len(secs))
	for _, s := range secs {
		secPCal[s] = cals[s].pCal[0]
		secRaw[s] = cals[s].bestRawObs
		secWin[s] = cals[s].bestStatObs
		secN[s] = cals[s].nStats
	}

	ms := ModeSummary{
		Name:          name,
		Sections:      secs,
		Fisher:        summarizeMetric(fisher, true),
		MaxP:          summarizeMetric(maxp, false),
		NaiveFisher:   summarizeMetric(naive, true),
		SectionPCal:   secPCal,
		SectionRawMin: secRaw,
		SectionWinner: secWin,
		SectionNStats: secN,
	}
	return ms, fisher, maxp
}

func allPerms4() [][4]string {
	cats := [4]string{"A", "B", "C", "D"}
	var out [][4]string
	for i := 0; i < 4; i++ {
		for j := 0; j < 4; j++ {
			if j == i {
				continue
			}
			for k := 0; k < 4; k++ {
				if k == i || k == j {
					continue
				}
				m := 6 - i - j - k
				out = append(out, [4]string{cats[i], cats[j], cats[k], cats[m]})
			}
		}
	}
	return out
}

func buildModes(secStats map[string][]statEntry, includeCounts bool) (map[string]ModeSummary, [][26]float64, [][26]float64, map[string]calResult) {
	modes := make(map[string]ModeSummary)
	all4 := []string{"K1", "K2", "K3", "K4"}
	k123 := []string{"K1", "K2", "K3"}
	k13 := []string{"K1", "K3"}

	type spec struct {
		name        string
		cat         string
		layer       string
		neutralOnly bool
		excludeSfx  string
		addK13      bool
	}
	specs := []spec{
		{"menu_M_both", "", "", false, "", true},
		{"menu_S_both", "", "", true, "", false},
		{"menu_M_no_ZIG5", "", "", false, ":B_ZIG5", false},
		{"menu_M_ct", "", "CT", false, "", false},
		{"menu_S_ct", "", "CT", true, "", false},
		{"cat_A_only", "A", "", true, "", false},
		{"cat_B_full", "B", "", false, "", false},
		{"cat_B_neutral", "B", "", true, "", false},
		{"cat_C_base", "C", "", true, "", false},
		{"cat_D_full", "D", "", false, "", false},
		{"cat_D_neutral", "D", "", true, "", false},
	}

	var menuMFisher, menuMMaxP [][26]float64
	var menuMCals map[string]calResult

	for _, sp := range specs {
		if sp.cat == "A" && !includeCounts {
			continue
		}
		cals := make(map[string]calResult, 4)
		ok := true
		for _, sec := range all4 {
			sub := filterEntries(secStats[sec], sp.cat, sp.layer, sp.neutralOnly, sp.excludeSfx)
			if len(sub) == 0 {
				ok = false
				break
			}
			cals[sec] = calibrateMinP(sub)
		}
		if !ok {
			continue
		}
		m4, f4, mp4 := combineSections(sp.name+"_all4", cals, all4)
		m123, _, _ := combineSections(sp.name+"_k123", cals, k123)
		modes[sp.name+"_all4"] = m4
		modes[sp.name+"_k123"] = m123
		if sp.addK13 {
			m13, _, _ := combineSections(sp.name+"_k13", cals, k13)
			modes[sp.name+"_k13"] = m13
		}
		if sp.name == "menu_M_both" {
			menuMFisher, menuMMaxP, menuMCals = f4, mp4, cals
		}
	}

	// Fixed (K1:A, K2:B, K3:C, K4:D) and best over all 24 one-to-one role permutations
	if includeCounts {
		perms := allPerms4()
		for _, tag := range []struct {
			name        string
			neutralOnly bool
		}{{"menu_M", false}, {"menu_S", true}} {
			catCal := make(map[string]calResult)
			for _, sec := range all4 {
				for _, cat := range []string{"A", "B", "C", "D"} {
					sub := filterEntries(secStats[sec], cat, "", tag.neutralOnly, "")
					catCal[sec+":"+cat] = calibrateMinP(sub)
				}
			}
			fixedCals := map[string]calResult{
				"K1": catCal["K1:A"],
				"K2": catCal["K2:B"],
				"K3": catCal["K3:C"],
				"K4": catCal["K4:D"],
			}
			mf, _, _ := combineSections("fixed_ABCD_"+tag.name, fixedCals, all4)
			modes["fixed_ABCD_"+tag.name] = mf

			M := len(catCal["K1:A"].pCal)
			fBest := make([][26]float64, M)
			mpBest := make([][26]float64, M)
			for b := 0; b < M; b++ {
				for l := 0; l < 26; l++ {
					fBest[b][l] = -1e9
					mpBest[b][l] = 2.0
				}
			}
			for _, pm := range perms {
				c1, c2, c3, c4 := catCal["K1:"+pm[0]].pCal, catCal["K2:"+pm[1]].pCal, catCal["K3:"+pm[2]].pCal, catCal["K4:"+pm[3]].pCal
				for b := 0; b < M; b++ {
					for l := 0; l < 26; l++ {
						p1, p2, p3, p4 := c1[b][l], c2[b][l], c3[b][l], c4[b][l]
						if p1 < 1e-12 {
							p1 = 1e-12
						}
						if p2 < 1e-12 {
							p2 = 1e-12
						}
						if p3 < 1e-12 {
							p3 = 1e-12
						}
						if p4 < 1e-12 {
							p4 = 1e-12
						}
						fv := -2.0 * (math.Log(p1) + math.Log(p2) + math.Log(p3) + math.Log(p4))
						mv := math.Max(math.Max(p1, p2), math.Max(p3, p4))
						if fv > fBest[b][l] {
							fBest[b][l] = fv
						}
						if mv < mpBest[b][l] {
							mpBest[b][l] = mv
						}
					}
				}
			}
			modes["best24_perm_ABCD_"+tag.name] = ModeSummary{
				Name:     "best24_perm_ABCD_" + tag.name,
				Sections: all4,
				Fisher:   summarizeMetric(fBest, true),
				MaxP:     summarizeMetric(mpBest, false),
			}
		}
	}

	return modes, menuMFisher, menuMMaxP, menuMCals
}

func extractNullStories(
	secStats map[string][]statEntry,
	menuMFisher [][26]float64,
	menuMMaxP [][26]float64,
	menuMCals map[string]calResult,
) []NullStory {
	nNull := len(menuMFisher) - 1
	if nNull <= 0 {
		return nil
	}
	type drawMax struct {
		b      int
		letter int
		val    float64
	}
	dm := make([]drawMax, nNull)
	for b := 1; b <= nNull; b++ {
		bestL, bestV := 0, menuMFisher[b][0]
		for l := 1; l < 26; l++ {
			if menuMFisher[b][l] > bestV {
				bestV, bestL = menuMFisher[b][l], l
			}
		}
		dm[b-1] = drawMax{b: b, letter: bestL, val: bestV}
	}
	sort.Slice(dm, func(i, j int) bool { return dm[i].val < dm[j].val })

	var out []NullStory
	for _, pct := range []int{50, 90, 95, 99} {
		idx := (pct * (nNull - 1)) / 100
		chosen := dm[idx]
		b, l := chosen.b, chosen.letter
		secs := make(map[string]string, 4)
		naiveF := 0.0
		for _, s := range []string{"K1", "K2", "K3", "K4"} {
			bestP := 2.0
			bestName := ""
			for _, e := range secStats[s] {
				if e.p[b][l] < bestP {
					bestP = e.p[b][l]
					bestName = e.name
				}
			}
			if bestP < 1e-12 {
				bestP = 1e-12
			}
			naiveF += -2.0 * math.Log(bestP)
			secs[s] = fmt.Sprintf("%s (%.4f->%.3f)", bestName, bestP, menuMCals[s].pCal[b][l])
		}
		out = append(out, NullStory{
			Percentile:  pct,
			Letter:      AZ[l : l+1],
			FisherCal:   chosen.val,
			FisherNaive: naiveF,
			MaxPCal:     menuMMaxP[b][l],
			Sections:    secs,
		})
	}
	return out
}

// RunAudit executes the complete pre-registered 26-letter Kryptos audit.
func RunAudit(cfg Config) (*Report, error) {
	if cfg.Draws < 10 {
		return nil, fmt.Errorf("draws must be at least 10 (got %d)", cfg.Draws)
	}
	if cfg.Workers <= 0 {
		cfg.Workers = runtime.NumCPU()
	}

	panel := LoadPanel()
	cs, err := LoadCorpusSource(cfg.CorpusPath)
	if err != nil {
		return nil, err
	}

	N := cfg.Draws
	if N > StreamingThreshold || cfg.ForceStream {
		verbose := cfg.Verbose || N > StreamingThreshold
		outG := runStreamEngine(panel, cs, N, cfg.Seed, cfg.Workers, false, verbose)
		var modesP map[string]ModeSummary
		if cfg.IncludeP {
			outP := runStreamEngine(panel, cs, N, cfg.Seed+1, cfg.Workers, true, verbose)
			modesP = outP.modesPrimary
		}
		return &Report{
			Draws:        N,
			RefDraws:     outG.refDraws,
			Engine:       "streaming_3stage",
			Seed:         cfg.Seed,
			Corpus:       cs.Label,
			K1Absence:    outG.k1Abs,
			NullGUnif:    outG.modesPrimary,
			NullGShuf:    outG.modesShuf,
			NullP:        modesP,
			NullExamples: outG.nullExamples,
			Slips:        OperationalSlips(panel),
		}, nil
	}

	M := N + 1
	k1pGen, k2pGen, k3pGen := cs.SampleTriples(N, cfg.Seed)

	// Build Null G arrays with row 0 = observed Kryptos.
	k1p := make([][]int, M)
	k1c := make([][]int, M)
	k2p := make([][]int, M)
	k2c := make([][]int, M)
	k3p := make([][]int, M)
	k3c := make([][]int, M)
	k4Unif := make([][]int, M)
	k4Shuf := make([][]int, M)

	k1p[0], k1c[0] = panel.K1pCodes, panel.K1cCodes
	k2p[0], k2c[0] = panel.K2pCodes, panel.K2cCodes
	k3p[0], k3c[0] = panel.K3pCodes, panel.K3cCodes
	k4Unif[0], k4Shuf[0] = panel.K4cCodes, panel.K4cCodes

	rK4 := newPRNG(cfg.Seed ^ 0x517cc1b727220a95)
	for b := 1; b < M; b++ {
		k1p[b] = k1pGen[b-1]
		k1c[b] = make([]int, 63)
		KAVigEncrypt(k1p[b], "PALIMPSEST", k1c[b])

		k2p[b] = k2pGen[b-1]
		k2c[b] = make([]int, 369)
		KAVigEncrypt(k2p[b], "ABSCISSA", k2c[b])

		k3p[b] = k3pGen[b-1]
		k3c[b] = make([]int, 336)
		for j := 0; j < 336; j++ {
			k3c[b][j] = k3p[b][panel.K3EncPerm[j]]
		}

		u := make([]int, 97)
		for j := 0; j < 97; j++ {
			u[j] = rK4.intn(26)
		}
		k4Unif[b] = u

		sh := make([]int, 97)
		copy(sh, panel.K4cCodes)
		rK4.shuffle(sh)
		k4Shuf[b] = sh
	}

	// Empirical K1c (PALIMPSEST) absence rates across the N synthetic K1c draws.
	absW, absC, absO, totAbs, ge3 := 0, 0, 0, 0, 0
	for b := 1; b < M; b++ {
		var cnt [26]int
		for _, v := range k1c[b] {
			cnt[v]++
		}
		if cnt[int('W'-'A')] == 0 {
			absW++
		}
		if cnt[int('C'-'A')] == 0 {
			absC++
		}
		if cnt[int('O'-'A')] == 0 {
			absO++
		}
		nMiss := 0
		for l := 0; l < 26; l++ {
			if cnt[l] == 0 {
				nMiss++
			}
		}
		totAbs += nMiss
		if nMiss >= 3 {
			ge3++
		}
	}
	k1Abs := K1AbsenceSummary{
		PZeroW:        float64(absW) / float64(N),
		PZeroC:        float64(absC) / float64(N),
		PZeroO:        float64(absO) / float64(N),
		MeanAbsent:    float64(totAbs) / float64(N),
		PAtLeastThree: float64(ge3) / float64(N),
	}

	// Evaluate Null G_unif
	secStatsUnif := map[string][]statEntry{
		"K1": evaluateSection("K1", k1c, k1p, panel, true, cfg.Workers),
		"K2": evaluateSection("K2", k2c, k2p, panel, true, cfg.Workers),
		"K3": evaluateSection("K3", k3c, k3p, panel, true, cfg.Workers),
		"K4": evaluateSection("K4", k4Unif, nil, panel, true, cfg.Workers),
	}
	modesUnif, menuMFisher, menuMMaxP, menuMCals := buildModes(secStatsUnif, true)
	nullStories := extractNullStories(secStatsUnif, menuMFisher, menuMMaxP, menuMCals)

	// Evaluate Null G_shuf (K1-K3 reused; K4 uses k4Shuf for B/C/D and keeps G_unif Category A)
	k4ShufEntries := evaluateSection("K4", k4Shuf, nil, panel, false, cfg.Workers)
	for _, e := range secStatsUnif["K4"] {
		if e.cat == "A" {
			k4ShufEntries = append(k4ShufEntries, e)
		}
	}
	sort.Slice(k4ShufEntries, func(i, j int) bool { return k4ShufEntries[i].name < k4ShufEntries[j].name })
	secStatsShuf := map[string][]statEntry{
		"K1": secStatsUnif["K1"],
		"K2": secStatsUnif["K2"],
		"K3": secStatsUnif["K3"],
		"K4": k4ShufEntries,
	}
	modesShuf, _, _, _ := buildModes(secStatsShuf, true)

	// Optional Null P (exact count-conditioned permutations per layer, arrangement B+C+D)
	var modesP map[string]ModeSummary
	if cfg.IncludeP {
		rP := newPRNG(cfg.Seed + 1)
		permLayer := func(obs []int) [][]int {
			out := make([][]int, M)
			out[0] = obs
			for b := 1; b < M; b++ {
				cp := make([]int, len(obs))
				copy(cp, obs)
				rP.shuffle(cp)
				out[b] = cp
			}
			return out
		}
		secStatsP := map[string][]statEntry{
			"K1": evaluateSection("K1", permLayer(panel.K1cCodes), permLayer(panel.K1pCodes), panel, false, cfg.Workers),
			"K2": evaluateSection("K2", permLayer(panel.K2cCodes), permLayer(panel.K2pCodes), panel, false, cfg.Workers),
			"K3": evaluateSection("K3", permLayer(panel.K3cCodes), permLayer(panel.K3pCodes), panel, false, cfg.Workers),
			"K4": evaluateSection("K4", permLayer(panel.K4cCodes), nil, panel, false, cfg.Workers),
		}
		modesP, _, _, _ = buildModes(secStatsP, false)
	}

	return &Report{
		Draws:        N,
		Engine:       "pooled",
		Seed:         cfg.Seed,
		Corpus:       cs.Label,
		K1Absence:    k1Abs,
		NullGUnif:    modesUnif,
		NullGShuf:    modesShuf,
		NullP:        modesP,
		NullExamples: nullStories,
		Slips:        OperationalSlips(panel),
	}, nil
}

func fmtP(p float64, draws int) string {
	if draws >= 100000 {
		return fmt.Sprintf("%.6f", p)
	}
	return fmt.Sprintf("%.4f", p)
}

func fmtPCal(p float64, draws int) string {
	if draws >= 100000 {
		return fmt.Sprintf("%.5f", p)
	}
	return fmt.Sprintf("%.3f", p)
}

func bestLetter(ranks [26]int, target int) int {
	for i := 0; i < 26; i++ {
		if ranks[i] == target {
			return i
		}
	}
	return 0
}

// String renders a human-readable summary of the 26-letter audit.
func (r *Report) String() string {
	var b strings.Builder
	wI, cI, oI := int('W'-'A'), int('C'-'A'), int('O'-'A')

	fmt.Fprintf(&b, "26-Letter \"Special Treatment\" & Forking-Paths Audit (K1-K4)\n")
	if r.Engine == "streaming_3stage" {
		fmt.Fprintf(&b, "Null draws: %d (3-stage streaming: ref=%d+%d, eval=%d) | Seed: %d | English null: %s\n\n",
			r.Draws, r.RefDraws, r.RefDraws, r.Draws, r.Seed, r.Corpus)
	} else {
		fmt.Fprintf(&b, "Null draws: %d | Seed: %d | English null: %s\n\n", r.Draws, r.Seed, r.Corpus)
	}

	fmt.Fprintf(&b, "K1c (PALIMPSEST) absence probabilities: O=%.2f%%, C=%.2f%%, W=%.2f%% (mean %.3f letters absent; >=3 in %.2f%%)\n\n",
		100*r.K1Absence.PZeroO, 100*r.K1Absence.PZeroC, 100*r.K1Absence.PZeroW,
		r.K1Absence.MeanAbsent, 100*r.K1Absence.PAtLeastThree)

	pW := 7
	if r.Draws >= 100000 {
		pW = 9
	}
	fmt.Fprintf(&b, "Headline Matrix (Primary Null G_unif: English -> PALIMPSEST/ABSCISSA/K3 + Uniform K4)\n")
	fmt.Fprintf(&b, "%-26s  %5s  %7s  %*s  %*s  %-15s  %-18s  %5s  %5s\n",
		"Mode", "W rnk", "FISHER", pW, "p_s(W)", pW, "FWER26", "#1 (FWER26)", "W MAXP (FWER)", "C rnk", "O rnk")
	fmt.Fprintf(&b, "%s\n", strings.Repeat("-", 108+2*(pW-7)))

	headlineKeys := []struct {
		key   string
		label string
	}{
		{"fixed_ABCD_menu_M", "fixed_ABCD (Menu M)"},
		{"fixed_ABCD_menu_S", "fixed_ABCD (Menu S)"},
		{"best24_perm_ABCD_menu_M", "best24_perm (Menu M)"},
		{"best24_perm_ABCD_menu_S", "best24_perm (Menu S)"},
		{"menu_M_both_all4", "menu_M_both (K1-K4)"},
		{"menu_M_no_ZIG5_all4", "menu_M minus ZIG5 (K1-K4)"},
		{"menu_S_both_all4", "menu_S_both (K1-K4)"},
		{"menu_M_ct_all4", "menu_M_ct (K1-K4)"},
		{"menu_S_ct_all4", "menu_S_ct (K1-K4)"},
		{"menu_M_both_k123", "Leave-K4-Out K1-K3 (M)"},
		{"menu_S_both_k123", "Leave-K4-Out K1-K3 (S)"},
		{"menu_M_no_ZIG5_k123", "K1-K3 minus ZIG5 (M)"},
		{"menu_M_both_k13", "K1+K3 only (Menu M)"},
		{"cat_A_only_all4", "Uniform Cat A (Counts)"},
		{"cat_B_full_all4", "Uniform Cat B (2D full)"},
		{"cat_C_base_all4", "Uniform Cat C (Bounds)"},
		{"cat_C_base_k123", "Uniform Cat C (K1-K3)"},
		{"cat_D_full_all4", "Uniform Cat D (1D full)"},
	}

	for _, item := range headlineKeys {
		m, ok := r.NullGUnif[item.key]
		if !ok {
			continue
		}
		l1 := bestLetter(m.Fisher.Rank, 1)
		top1 := fmt.Sprintf("%c (%s)", AZ[l1], fmtP(m.Fisher.FWER26[l1], r.Draws))
		mpStr := fmt.Sprintf("#%2d %.3f (%s)", m.MaxP.Rank[wI], m.MaxP.Obs[wI], fmtP(m.MaxP.FWER26[wI], r.Draws))
		fmt.Fprintf(&b, "%-26s  #%2d    %7.2f  %*s  %*s  %-15s  %-18s  #%2d    #%2d\n",
			item.label,
			m.Fisher.Rank[wI], m.Fisher.Obs[wI],
			pW, fmtP(m.Fisher.PSingle[wI], r.Draws),
			pW, fmtP(m.Fisher.FWER26[wI], r.Draws),
			top1, mpStr,
			m.Fisher.Rank[cI], m.Fisher.Rank[oI])
	}

	// Sensitivity check across Null G_shuf & Null P
	fmt.Fprintf(&b, "\nNull Sensitivity (menu_M_both vs menu_S_both, K1-K4):\n")
	for _, src := range []struct {
		name string
		m    map[string]ModeSummary
	}{
		{"Null G_unif", r.NullGUnif},
		{"Null G_shuf", r.NullGShuf},
		{"Null P (arrangement)", r.NullP},
	} {
		if src.m == nil {
			continue
		}
		mm := src.m["menu_M_both_all4"]
		ms := src.m["menu_S_both_all4"]
		l1s := bestLetter(ms.Fisher.Rank, 1)
		fmt.Fprintf(&b, "  %-20s | Menu M: W=#%2d FWER=%s | Menu S: W=#%2d FWER=%s (#1=%c %s)\n",
			src.name,
			mm.Fisher.Rank[wI], fmtP(mm.Fisher.FWER26[wI], r.Draws),
			ms.Fisher.Rank[wI], fmtP(ms.Fisher.FWER26[wI], r.Draws),
			AZ[l1s], fmtP(ms.Fisher.FWER26[l1s], r.Draws))
	}

	// Top letters + W, Q, C, O in menu_M_both_all4
	mm := r.NullGUnif["menu_M_both_all4"]
	fmt.Fprintf(&b, "\nPer-Section Breakdown (Menu M, Null G_unif — winning stat & calibrated p_cal):\n")
	fmt.Fprintf(&b, "%-4s  %5s  %7s  %*s  %-27s  %-27s  %-27s  %-27s\n",
		"Ltr", "Rank", "FISHER", pW, "FWER26", "K1", "K2", "K3", "K4")
	fmt.Fprintf(&b, "%s\n", strings.Repeat("-", 136+(pW-7)))
	order := make([]int, 26)
	for i := range order {
		order[i] = i
	}
	sort.Slice(order, func(i, j int) bool { return mm.Fisher.Rank[order[i]] < mm.Fisher.Rank[order[j]] })
	shown := map[int]bool{}
	var toShow []int
	for _, l := range order[:8] {
		toShow = append(toShow, l)
		shown[l] = true
	}
	for _, l := range []int{oI, cI} {
		if !shown[l] {
			toShow = append(toShow, l)
			shown[l] = true
		}
	}
	for _, l := range toShow {
		fmt.Fprintf(&b, " %-2c   #%2d    %7.2f  %*s  %-27s  %-27s  %-27s  %-27s\n",
			AZ[l], mm.Fisher.Rank[l], mm.Fisher.Obs[l], pW, fmtP(mm.Fisher.FWER26[l], r.Draws),
			fmt.Sprintf("%s (%s)", mm.SectionWinner["K1"][l], fmtPCal(mm.SectionPCal["K1"][l], r.Draws)),
			fmt.Sprintf("%s (%s)", mm.SectionWinner["K2"][l], fmtPCal(mm.SectionPCal["K2"][l], r.Draws)),
			fmt.Sprintf("%s (%s)", mm.SectionWinner["K3"][l], fmtPCal(mm.SectionPCal["K3"][l], r.Draws)),
			fmt.Sprintf("%s (%s)", mm.SectionWinner["K4"][l], fmtPCal(mm.SectionPCal["K4"][l], r.Draws)))
	}

	if len(r.NullExamples) > 0 {
		fmt.Fprintf(&b, "\nPure-Noise #1-Letter Forking-Paths Stories (Menu M, Null G_unif):\n")
		for _, ex := range r.NullExamples {
			fmt.Fprintf(&b, "  p%02d null (%s, F_cal=%5.2f, F_naive=%5.2f, MAXP=%.3f): K1=%s | K2=%s | K3=%s | K4=%s\n",
				ex.Percentile, ex.Letter, ex.FisherCal, ex.FisherNaive, ex.MaxPCal,
				ex.Sections["K1"], ex.Sections["K2"], ex.Sections["K3"], ex.Sections["K4"])
		}
	}

	return b.String()
}
