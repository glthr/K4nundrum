package alphabet

import (
	"math"
	"strings"
	"testing"
)

func TestLoadPanelGroundTruth(t *testing.T) {
	p := LoadPanel()
	if len(p.K1c) != 63 || len(p.K2c) != 369 || len(p.K3c) != 336 || len(p.K4c) != 97 {
		t.Fatalf("unexpected section lengths: %d %d %d %d", len(p.K1c), len(p.K2c), len(p.K3c), len(p.K4c))
	}
	if !strings.HasPrefix(p.K1p, "BETWEENSUBTLESHADING") || !strings.Contains(p.K1p, "IQLUSION") {
		t.Fatalf("unexpected K1p: %s", p.K1p)
	}
	if !strings.HasPrefix(p.K2p, "ITWASTOTALLYINVISIBLE") || !strings.Contains(p.K2p, "ONLYWW") || !strings.HasSuffix(p.K2p, "IDBYROWS") {
		t.Fatalf("unexpected K2p: %s", p.K2p)
	}
	if !strings.HasPrefix(p.K3p, "SLOWLYDESPARATLYSLOWLY") || !strings.HasSuffix(p.K3p, "Q") {
		t.Fatalf("unexpected K3p: %s", p.K3p)
	}
	// Verify K3 encryption permutation reproduces K3c verbatim.
	var k3Check strings.Builder
	for j := 0; j < 336; j++ {
		k3Check.WriteByte(p.K3p[p.K3EncPerm[j]])
	}
	if k3Check.String() != p.K3c {
		t.Fatalf("K3EncPerm mismatch")
	}
	// Verify K1c absent letters are exactly C, O, W.
	var missing []byte
	for i := 0; i < 26; i++ {
		if !strings.ContainsRune(p.K1c, rune(AZ[i])) {
			missing = append(missing, AZ[i])
		}
	}
	if string(missing) != "COW" {
		t.Fatalf("expected K1c missing COW, got %s", string(missing))
	}
	if p.K3c[335] != 'W' || p.K3p[335] != 'Q' {
		t.Fatalf("unexpected K3 end letters: CT=%c PT=%c", p.K3c[335], p.K3p[335])
	}
}

// Brute-force reference grid statistics (no bitmasks) to cross-check computeGridStats.
func bruteGridStats(g []int, R, C int) [26][NumGridStats]float64 {
	var out [26][NumGridStats]float64
	nan := math.NaN()
	type pt struct{ r, c int }

	for l := 0; l < 26; l++ {
		for s := 0; s < NumGridStats; s++ {
			out[l][s] = nan
		}
		var pts []pt
		S := make(map[pt]bool)
		for r := 0; r < R; r++ {
			for c := 0; c < C; c++ {
				if g[r*C+c] == l {
					p := pt{r, c}
					pts = append(pts, p)
					S[p] = true
				}
			}
		}
		k := len(pts)
		if k < 3 {
			continue
		}
		if k >= 4 {
			rect, rect3 := 0, 0
			for r1 := 0; r1 < R; r1++ {
				for r2 := r1 + 1; r2 < R; r2++ {
					sh := 0
					for c := 0; c < C; c++ {
						if S[pt{r1, c}] && S[pt{r2, c}] {
							sh++
						}
					}
					if sh >= 2 {
						rect += sh * (sh - 1) / 2
					}
					if sh >= 3 {
						rect3++
					}
				}
			}
			out[l][0] = float64(rect)
			if k >= 6 {
				out[l][10] = float64(rect3)
			}
		}
		cc := make(map[pt]int)
		cv := make(map[int]int)
		ch := make(map[int]int)
		for _, p := range pts {
			cc[pt{2 * p.r, 2 * p.c}]++
			cv[2*p.c]++
			ch[2*p.r]++
		}
		ap3, line4 := 0, 0
		for i := 0; i < k; i++ {
			for j := i + 1; j < k; j++ {
				a, b := pts[i], pts[j]
				cc[pt{a.r + b.r, a.c + b.c}] += 2
				if a.r == b.r {
					cv[a.c+b.c] += 2
				}
				if a.c == b.c {
					ch[a.r+b.r] += 2
				}
				if (a.r+b.r)%2 == 0 && (a.c+b.c)%2 == 0 && S[pt{(a.r + b.r) / 2, (a.c + b.c) / 2}] {
					ap3++
				}
				if k >= 4 {
					dr, dc := b.r-a.r, b.c-a.c
					if S[pt{b.r + dr, b.c + dc}] && S[pt{b.r + 2*dr, b.c + 2*dc}] {
						line4++
					}
				}
			}
		}
		symc, pg := 0, 0
		for _, v := range cc {
			if v > symc {
				symc = v
			}
			if k >= 4 && v >= 4 {
				pairs := v / 2
				pg += pairs * (pairs - 1) / 2
			}
		}
		symv, symh := 0, 0
		for _, v := range cv {
			if v > symv {
				symv = v
			}
		}
		for _, v := range ch {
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
		if k >= 5 {
			zig, wav, x5 := 0, 0, 0
			for _, p := range pts {
				for _, d := range []int{1, -1} {
					for s := 1; s <= 7; s++ {
						if S[pt{p.r + d, p.c + s}] && S[pt{p.r, p.c + 2*s}] &&
							S[pt{p.r + d, p.c + 3*s}] && S[pt{p.r, p.c + 4*s}] {
							zig++
						}
					}
					for s := 1; s <= 8; s++ {
						if S[pt{p.r + d, p.c + s}] && S[pt{p.r, p.c + 2*s}] &&
							S[pt{p.r - d, p.c + 3*s}] && S[pt{p.r, p.c + 4*s}] {
							wav++
						}
					}
				}
				for a := 1; p.r+2*a < R; a++ {
					for b := 1; p.c+2*b < C; b++ {
						if S[pt{p.r, p.c + 2*b}] && S[pt{p.r + 2*a, p.c}] &&
							S[pt{p.r + 2*a, p.c + 2*b}] && S[pt{p.r + a, p.c + b}] {
							x5++
						}
					}
				}
			}
			out[l][7] = float64(zig)
			out[l][8] = float64(wav)
			out[l][9] = float64(x5)
		}
		if k >= 4 {
			diam, cross := 0, 0
			for r := 1; r < R-1; r++ {
				for c := 1; c < C-1; c++ {
					for a := 1; r-a >= 0 && r+a < R; a++ {
						if S[pt{r - a, c}] && S[pt{r + a, c}] {
							for b := 1; c-b >= 0 && c+b < C; b++ {
								if S[pt{r, c - b}] && S[pt{r, c + b}] {
									diam++
									if k >= 5 && S[pt{r, c}] {
										cross++
									}
								}
							}
						}
					}
				}
			}
			out[l][12] = float64(diam)
			if k >= 5 {
				out[l][11] = float64(cross)
			}
		}
	}
	return out
}

func TestGridStatsAndKryptosLandmarks(t *testing.T) {
	p := LoadPanel()
	var sc gridScratch
	var got [26][NumGridStats]float64

	// Cross-check fast grid kernel against brute-force on Kryptos engraved layers.
	layers := []struct {
		name string
		seq  []int
		tpl  GridTemplate
	}{
		{"K1c", p.K1cCodes, p.Templates["K1"]},
		{"K1p", p.K1pCodes, p.Templates["K1"]},
		{"K2c", p.K2cCodes, p.Templates["K2"]},
		{"K2p", p.K2pCodes, p.Templates["K2"]},
		{"K3c", p.K3cCodes, p.Templates["K3"]},
		{"K4c", p.K4cCodes, p.Templates["K4"]},
	}
	for _, ly := range layers {
		buf := make([]int, ly.tpl.Rows*ly.tpl.Cols)
		FillEngravedGrid(ly.seq, ly.tpl, buf)
		computeGridStats(buf, ly.tpl.Rows, ly.tpl.Cols, &sc, &got)
		want := bruteGridStats(buf, ly.tpl.Rows, ly.tpl.Cols)
		for l := 0; l < 26; l++ {
			for s := 0; s < NumGridStats; s++ {
				if math.IsNaN(want[l][s]) != math.IsNaN(got[l][s]) {
					t.Fatalf("%s letter %c stat %s NaN mismatch: got %v want %v", ly.name, AZ[l], GridStatNames[s], got[l][s], want[l][s])
				}
				if !math.IsNaN(want[l][s]) && got[l][s] != want[l][s] {
					t.Fatalf("%s letter %c stat %s mismatch: got %v want %v", ly.name, AZ[l], GridStatNames[s], got[l][s], want[l][s])
				}
			}
		}
		if ly.name == "K2p" {
			wI := int('W' - 'A')
			if got[wI][7] != 1.0 {
				t.Fatalf("expected K2p W B_ZIG5=1, got %v", got[wI][7])
			}
			for l := 0; l < 26; l++ {
				if l != wI && !math.IsNaN(got[l][7]) && got[l][7] != 0.0 {
					t.Fatalf("expected K2p %c B_ZIG5=0, got %v", AZ[l], got[l][7])
				}
			}
		}
	}

	// Cross-check on 25 random grids.
	r := newPRNG(99999)
	for trial := 0; trial < 25; trial++ {
		R := 2 + r.intn(14)
		C := 6 + r.intn(26)
		g := make([]int, R*C)
		for i := range g {
			g[i] = r.intn(26)
		}
		if trial%3 == 0 {
			g[0] = BlockCell
			g[R*C-1] = NoCell
		}
		computeGridStats(g, R, C, &sc, &got)
		want := bruteGridStats(g, R, C)
		for l := 0; l < 26; l++ {
			for s := 0; s < NumGridStats; s++ {
				if math.IsNaN(want[l][s]) != math.IsNaN(got[l][s]) || (!math.IsNaN(want[l][s]) && got[l][s] != want[l][s]) {
					t.Fatalf("random grid trial %d letter %c stat %s mismatch: got %v want %v", trial, AZ[l], GridStatNames[s], got[l][s], want[l][s])
				}
			}
		}
	}

	// Verify K3 and K4 1D landmarks.
	var sq seqScratch
	var dOut [26][NumSeqStats]float64
	wI := int('W' - 'A')

	computeSeqStats(p.K3pCodes, &sq, &dOut)
	if dOut[wI][12] != 1.0 {
		t.Fatalf("expected K3p W D_F3S=1, got %v", dOut[wI][12])
	}
	computeSeqStats(p.K3cCodes, &sq, &dOut)
	if dOut[wI][12] != 1.0 {
		t.Fatalf("expected K3c W D_F3S=1, got %v", dOut[wI][12])
	}
	computeSeqStats(p.K4cCodes, &sq, &dOut)
	if dOut[wI][5] != 1.0 || dOut[wI][9] != 1.0 {
		t.Fatalf("expected K4c W D_SYMW=1 and D_SEP_EQ=1, got %v, %v", dOut[wI][5], dOut[wI][9])
	}
	for l := 0; l < 26; l++ {
		if l != wI {
			if !math.IsNaN(dOut[l][5]) && dOut[l][5] != 0.0 {
				t.Fatalf("unexpected K4c %c D_SYMW=%v", AZ[l], dOut[l][5])
			}
			if !math.IsNaN(dOut[l][9]) && dOut[l][9] != 0.0 {
				t.Fatalf("unexpected K4c %c D_SEP_EQ=%v", AZ[l], dOut[l][9])
			}
		}
	}
}

func TestOperationalSlips(t *testing.T) {
	p := LoadPanel()
	slips := OperationalSlips(p)
	w := slips[int('W'-'A')]
	if !w.DroppedToZeroK1 || len(w.SectionsTouched) != 3 {
		t.Fatalf("unexpected W slip record: %+v", w)
	}
	l := slips[int('L'-'A')]
	if l.DroppedToZeroK1 || len(l.SectionsTouched) != 3 {
		t.Fatalf("unexpected L slip record: %+v", l)
	}
}

func TestRunAuditDeterministic(t *testing.T) {
	cfg := Config{
		Draws:    60,
		Seed:     20261129,
		Workers:  2,
		IncludeP: true,
	}
	r1, err := RunAudit(cfg)
	if err != nil {
		t.Fatalf("RunAudit failed: %v", err)
	}
	r2, err := RunAudit(cfg)
	if err != nil {
		t.Fatalf("RunAudit second run failed: %v", err)
	}
	if r1.String() != r2.String() {
		t.Fatalf("RunAudit not deterministic for fixed seed")
	}
	mm := r1.NullGUnif["menu_M_both_all4"]
	for l := 0; l < 26; l++ {
		if mm.Fisher.PSingle[l] <= 0 || mm.Fisher.PSingle[l] > 1 {
			t.Fatalf("invalid p_single for %c: %v", AZ[l], mm.Fisher.PSingle[l])
		}
		if mm.Fisher.FWER26[l] < mm.Fisher.PSingle[l]-1e-12 || mm.Fisher.FWER26[l] > 1 {
			t.Fatalf("invalid FWER26 for %c: fwer=%v ps=%v", AZ[l], mm.Fisher.FWER26[l], mm.Fisher.PSingle[l])
		}
	}
}

// Brute-force reference 1D sequence stats (no bitmasks) to cross-check computeSeqStats.
func bruteSeqStats(seq []int) [26][NumSeqStats]float64 {
	var out [26][NumSeqStats]float64
	n := len(seq)
	nan := math.NaN()
	wMax := n / 2
	if wMax > 48 {
		wMax = 48
	}
	for l := 0; l < 26; l++ {
		for s := 0; s < NumSeqStats; s++ {
			out[l][s] = nan
		}
		var pos []int
		for i, v := range seq {
			if v == l {
				pos = append(pos, i)
			}
		}
		k := len(pos)
		if k >= 2 {
			h1, h2 := 0, 0
			for _, pi := range pos {
				if pi < n/2 {
					h1++
				} else if pi >= (n+1)/2 {
					h2++
				}
			}
			d := h1 - h2
			if d < 0 {
				d = -d
			}
			out[l][7] = float64(d)
		}
		if k < 3 {
			continue
		}
		// 0, 1, 4
		ng := k - 1
		sumG, sumG2 := 0.0, 0.0
		bestRun, curRun, prevD := 1, 1, -1
		for j := 0; j < ng; j++ {
			d := pos[j+1] - pos[j]
			sumG += float64(d)
			sumG2 += float64(d * d)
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
		out[l][1] = -float64(pos[k-1]-pos[0]) / float64(n)
		out[l][4] = float64(bestRun)

		// 2: D_SYM1, 3: D_PG1
		tab := make(map[int]int)
		for _, pi := range pos {
			tab[2*pi]++
		}
		for i := 0; i < k; i++ {
			for j := i + 1; j < k; j++ {
				tab[pos[i]+pos[j]] += 2
			}
		}
		sym1, pg1 := 0, 0
		for _, v := range tab {
			if v > sym1 {
				sym1 = v
			}
			if k >= 4 && v >= 4 {
				pairs := v / 2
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
				grid := make(map[[2]int]bool)
				for _, pi := range pos {
					grid[[2]int{pi / w, pi % w}] = true
				}
				foundAny, foundFull := false, false
				for r1 := 0; r1 <= (n-1)/w && !foundAny; r1++ {
					for r2 := r1 + 1; r2 <= (n-1)/w && !foundAny; r2++ {
						for c := 0; c < w/2; c++ {
							mc := w - 1 - c
							if grid[[2]int{r1, c}] && grid[[2]int{r1, mc}] &&
								grid[[2]int{r2, c}] && grid[[2]int{r2, mc}] {
								foundAny = true
								break
							}
						}
					}
				}
				if H >= 3 {
					for r1 := 0; r1 < H/2 && !foundFull; r1++ {
						r2 := H - 1 - r1
						for c := 0; c < w/2; c++ {
							mc := w - 1 - c
							if grid[[2]int{r1, c}] && grid[[2]int{r1, mc}] &&
								grid[[2]int{r2, c}] && grid[[2]int{r2, mc}] {
								foundFull = true
								break
							}
						}
					}
				}
				if foundAny {
					symwAny++
				}
				if foundFull {
					symw++
				}
			}
			out[l][5] = float64(symw)
			out[l][6] = float64(symwAny)
		}
	}
	return out
}

func TestSeqStatsBitExact(t *testing.T) {
	p := LoadPanel()
	var sc seqScratch
	var got [26][NumSeqStats]float64

	seqs := [][]int{
		p.K1cCodes, p.K1pCodes, p.K2cCodes, p.K2pCodes, p.K3cCodes, p.K3pCodes, p.K4cCodes,
	}
	r := newPRNG(77777)
	for trial := 0; trial < 20; trial++ {
		n := 50 + r.intn(320)
		s := make([]int, n)
		for i := range s {
			s[i] = r.intn(26)
		}
		seqs = append(seqs, s)
	}
	for idx, seq := range seqs {
		computeSeqStats(seq, &sc, &got)
		want := bruteSeqStats(seq)
		for l := 0; l < 26; l++ {
			for st := 0; st <= 7; st++ {
				if math.IsNaN(want[l][st]) != math.IsNaN(got[l][st]) {
					t.Fatalf("seq %d letter %c stat %s NaN mismatch: got %v want %v", idx, AZ[l], SeqStatNames[st], got[l][st], want[l][st])
				}
				if !math.IsNaN(want[l][st]) && math.Abs(got[l][st]-want[l][st]) > 1e-12 {
					t.Fatalf("seq %d letter %c stat %s mismatch: got %v want %v", idx, AZ[l], SeqStatNames[st], got[l][st], want[l][st])
				}
			}
		}
	}
}

func TestRunAuditStreamingDeterministic(t *testing.T) {
	cfg1 := Config{
		Draws:       120,
		Seed:        20261129,
		Workers:     1,
		IncludeP:    true,
		ForceStream: true,
	}
	cfg4 := cfg1
	cfg4.Workers = 4

	r1, err := RunAudit(cfg1)
	if err != nil {
		t.Fatalf("RunAudit streaming (1 worker) failed: %v", err)
	}
	r4, err := RunAudit(cfg4)
	if err != nil {
		t.Fatalf("RunAudit streaming (4 workers) failed: %v", err)
	}
	if r1.Engine != "streaming_3stage" || r1.RefDraws != 120 {
		t.Fatalf("unexpected streaming metadata: engine=%q ref=%d", r1.Engine, r1.RefDraws)
	}
	if r1.String() != r4.String() {
		t.Fatalf("streaming RunAudit not deterministic across worker counts:\n--- 1w ---\n%s\n--- 4w ---\n%s", r1.String(), r4.String())
	}

	// Compare exact set of mode keys against pooled engine.
	rPool, err := RunAudit(Config{Draws: 40, Seed: 20261129, Workers: 2, IncludeP: true})
	if err != nil {
		t.Fatalf("pooled RunAudit failed: %v", err)
	}
	for k := range rPool.NullGUnif {
		if _, ok := r1.NullGUnif[k]; !ok {
			t.Fatalf("streaming NullGUnif missing mode %s", k)
		}
		if _, ok := r1.NullGShuf[k]; !ok {
			t.Fatalf("streaming NullGShuf missing mode %s", k)
		}
	}
	for k := range rPool.NullP {
		if _, ok := r1.NullP[k]; !ok {
			t.Fatalf("streaming NullP missing mode %s", k)
		}
	}

	mm := r1.NullGUnif["menu_M_both_all4"]
	for l := 0; l < 26; l++ {
		if mm.Fisher.PSingle[l] <= 0 || mm.Fisher.PSingle[l] > 1 {
			t.Fatalf("invalid streaming p_single for %c: %v", AZ[l], mm.Fisher.PSingle[l])
		}
		if mm.Fisher.FWER26[l] < mm.Fisher.PSingle[l]-1e-12 || mm.Fisher.FWER26[l] > 1 {
			t.Fatalf("invalid streaming FWER26 for %c: fwer=%v ps=%v", AZ[l], mm.Fisher.FWER26[l], mm.Fisher.PSingle[l])
		}
	}
	if mm.Fisher.NullBestMedian <= 0 || mm.Fisher.NullBestQ95 < mm.Fisher.NullBestMedian {
		t.Fatalf("invalid streaming NullBest quantiles: med=%v q95=%v", mm.Fisher.NullBestMedian, mm.Fisher.NullBestQ95)
	}
	if len(r1.NullExamples) != 4 {
		t.Fatalf("expected 4 streaming NullExamples, got %d", len(r1.NullExamples))
	}
}
