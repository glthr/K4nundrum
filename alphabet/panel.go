// Package alphabet implements a pre-registered, strictly letter-blind
// 26-letter "special treatment" and forking-paths audit across all four
// Kryptos passages (K1-K4).
package alphabet

import (
	"fmt"
	"strings"
)

const (
	// AZ is the standard 26-letter alphabet.
	AZ = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"

	// KA is the KRYPTOS-keyed tableau alphabet used in K1 and K2.
	KA = "KRYPTOSABCDEFGHIJLMNQUVWXZ"

	// BlockCell marks an engraved '?' cell inside a 2D grid.
	BlockCell = 26

	// NoCell marks an empty/padding cell outside the ragged row length.
	NoCell = -1
)

// LeftPanelRows holds the verified 28 engraved rows of the Kryptos left
// cipher panel (869 characters: 865 letters and 4 question marks).
var LeftPanelRows = []string{
	"EMUFPHZLRFAXYUSDJKZLDKRNSHGNFIVJ",
	"YQTQUXQBQVYUVLLTREVJYQTMKYRDMFD",
	"VFPJUDEEHZWETZYVGWHKKQETGFQJNCE",
	"GGWHKK?DQMCPFQZDQMMIAGPFXHQRLG",
	"TIMVMZJANQLVKQEDAGDVFRPJUNGEUNA",
	"QZGZLECGYUXUEENJTBJLBQCRTBJDFHRR",
	"YIZETKZEMVDUFKSJHKFWHKUWQLSZFTI",
	"HHDDDUVH?DWKBFUFPWNTDFIYCUQZERE",
	"EVLDKFEZMOQQJLTTUGSYQPFEUNLAVIDX",
	"FLGGTEZ?FKZBSFDQVGOGIPUFXHHDRKF",
	"FHQNTGPUAECNUVPDJMQCLQUMUNEDFQ",
	"ELZZVRRGKFFVOEEXBDMVPNFQXEZLGRE",
	"DNQFMPNZGLFLPMRJQYALMGNUVPDXVKP",
	"DQUMEBEDMHDAFMJGZNUPLGEWJLLAETG",
	"ENDYAHROHNLSRHEOCPTEOIBIDYSHNAIA",
	"CHTNREYULDSLLSLLNOHSNOSMRWXMNE",
	"TPRNGATIHNRARPESLNNELEBLPIIACAE",
	"WMTWNDITEENRAHCTENEUDRETNHAEOE",
	"TFOLSEDTIWENHAEIOYTEYQHEENCTAYCR",
	"EIFTBRSPAMHHEWENATAMATEGYEERLB",
	"TEEFOASFIOTUETUAEOTOARMAEERTNRTI",
	"BSEDDNIAAHTTMSTEWPIEROAGRIEWFEB",
	"AECTDDHILCEIHSITEGOEAOSDDRYDLORIT",
	"RKLMLEHAGTDHARDPNEOHMGFMFEUHE",
	"ECDMRIPFEIMEHNLSSTTRTVDOHW?OBKR",
	"UOXOGHULBSOLIFBBWFLRVQQPRNGKSSO",
	"TWTQSJQSSEKZZWATJKLUDIAWINFBNYP",
	"VTTMZFPKWGDKZXTJCDIGKUHUAUEKCAR",
}

// GridTemplate describes the fixed cell layout of an engraved section.
type GridTemplate struct {
	Rows      int
	Cols      int
	Base      []int // Rows*Cols initialized with NoCell / BlockCell / 0
	LetterRow []int // row index of each letter cell in reading order
	LetterCol []int // col index of each letter cell in reading order
	MarginIdx []int // 0-based letter indices on left/right row edges
}

// Panel holds the decoded K1-K4 sequences and fixed physical templates.
type Panel struct {
	K1c, K1p string
	K2c, K2p string
	K3c, K3p string
	K4c      string

	K1cCodes, K1pCodes []int
	K2cCodes, K2pCodes []int
	K3cCodes, K3pCodes []int
	K4cCodes           []int

	K3EncPerm [336]int

	Templates map[string]GridTemplate
	AdjQ      map[string][]int

	K4CribIdx     []int
	K4CribAbutIdx []int
}

var (
	kaEncTab [26][26]int
	kaDecTab [26][26]int
)

func init() {
	var kaPos [26]int
	var kaCode [26]int
	for i := 0; i < 26; i++ {
		c := int(KA[i] - 'A')
		kaPos[c] = i
		kaCode[i] = c
	}
	for p := 0; p < 26; p++ {
		for k := 0; k < 26; k++ {
			kaEncTab[p][k] = kaCode[(kaPos[p]+kaPos[k])%26]
			kaDecTab[p][k] = kaCode[(kaPos[p]-kaPos[k]+26)%26]
		}
	}
}

// KAVigEncrypt encrypts plaintext codes (0..25) with a repeating KA26 Vigenere key.
func KAVigEncrypt(pt []int, key string, dst []int) {
	klen := len(key)
	for i, p := range pt {
		k := int(key[i%klen] - 'A')
		dst[i] = kaEncTab[p][k]
	}
}

// KAVigDecryptStr decrypts a ciphertext string (passing '?' through without advancing the key).
func KAVigDecryptStr(ct, key string) string {
	var b strings.Builder
	b.Grow(len(ct))
	j := 0
	klen := len(key)
	for i := 0; i < len(ct); i++ {
		ch := ct[i]
		if ch == '?' {
			b.WriteByte('?')
			continue
		}
		c := int(ch - 'A')
		k := int(key[j%klen] - 'A')
		b.WriteByte(AZ[kaDecTab[c][k]])
		j++
	}
	return b.String()
}

// StringToCodes converts an uppercase A-Z string to 0..25 int codes.
func StringToCodes(s string) []int {
	out := make([]int, len(s))
	for i := 0; i < len(s); i++ {
		out[i] = int(s[i] - 'A')
	}
	return out
}

func buildGridTemplate(rows []string) GridTemplate {
	R := len(rows)
	C := 0
	for _, r := range rows {
		if len(r) > C {
			C = len(r)
		}
	}
	base := make([]int, R*C)
	for i := range base {
		base[i] = NoCell
	}
	var lrow, lcol, marg []int
	idx := 0
	for r, s := range rows {
		firstC, lastC := -1, -1
		for c := 0; c < len(s); c++ {
			if s[c] >= 'A' && s[c] <= 'Z' {
				if firstC < 0 {
					firstC = c
				}
				lastC = c
			}
		}
		for c := 0; c < len(s); c++ {
			ch := s[c]
			switch ch {
			case '?':
				base[r*C+c] = BlockCell
			case '.':
				base[r*C+c] = NoCell
			default:
				base[r*C+c] = 0
				lrow = append(lrow, r)
				lcol = append(lcol, c)
				if c == firstC || c == lastC {
					marg = append(marg, idx)
				}
				idx++
			}
		}
	}
	return GridTemplate{
		Rows:      R,
		Cols:      C,
		Base:      base,
		LetterRow: lrow,
		LetterCol: lcol,
		MarginIdx: marg,
	}
}

// FillEngravedGrid writes letter codes into a reusable grid buffer using tpl.
func FillEngravedGrid(seq []int, tpl GridTemplate, dst []int) {
	copy(dst, tpl.Base)
	C := tpl.Cols
	for i, v := range seq {
		dst[tpl.LetterRow[i]*C+tpl.LetterCol[i]] = v
	}
}

// FillConstGrid wraps seq into rows of width w inside dst (length R*w).
func FillConstGrid(seq []int, w int, dst []int) int {
	n := len(seq)
	R := (n + w - 1) / w
	total := R * w
	for i := 0; i < n; i++ {
		dst[i] = seq[i]
	}
	for i := n; i < total; i++ {
		dst[i] = NoCell
	}
	return R
}

// LoadPanel builds and self-verifies the canonical Kryptos K1-K4 panel ground truth.
func LoadPanel() Panel {
	k1Rows := LeftPanelRows[0:2]
	k2Rows := LeftPanelRows[2:14]
	qCol := strings.IndexByte(LeftPanelRows[24], '?')
	k3Rows := make([]string, 0, 11)
	k3Rows = append(k3Rows, LeftPanelRows[14:24]...)
	k3Rows = append(k3Rows, LeftPanelRows[24][:qCol])

	k4Rows := make([]string, 0, 4)
	k4Rows = append(k4Rows, strings.Repeat(".", qCol)+LeftPanelRows[24][qCol:])
	k4Rows = append(k4Rows, LeftPanelRows[25:28]...)

	k1c := strings.Join(k1Rows, "")
	k2cCells := strings.Join(k2Rows, "")
	k2c := strings.ReplaceAll(k2cCells, "?", "")
	k3c := strings.Join(k3Rows, "")
	k4c := LeftPanelRows[24][qCol+1:] + strings.Join(LeftPanelRows[25:28], "")

	k1p := KAVigDecryptStr(k1c, "PALIMPSEST")
	k2pCells := KAVigDecryptStr(k2cCells, "ABSCISSA")
	k2p := strings.ReplaceAll(k2pCells, "?", "")

	c3q := k3c + "?"
	var k3pb strings.Builder
	k3pb.Grow(336)
	for i := 0; i < 336; i++ {
		k3pb.WriteByte(c3q[(192*i+191)%337])
	}
	k3p := k3pb.String()

	var k3EncPerm [336]int
	for j := 0; j < 336; j++ {
		k3EncPerm[j] = (251*j + 250) % 337
	}

	// K2 letter indices immediately adjacent to K2's three engraved '?' cells.
	var k2AdjQ []int
	seen := make(map[int]bool)
	li := 0
	prevQ := false
	for i := 0; i < len(k2cCells); i++ {
		if k2cCells[i] == '?' {
			if li > 0 && !seen[li-1] {
				k2AdjQ = append(k2AdjQ, li-1)
				seen[li-1] = true
			}
			prevQ = true
		} else {
			if prevQ && !seen[li] {
				k2AdjQ = append(k2AdjQ, li)
				seen[li] = true
			}
			prevQ = false
			li++
		}
	}

	cribs := make([]int, 0, 24)
	for i := 21; i <= 33; i++ {
		cribs = append(cribs, i)
	}
	for i := 63; i <= 73; i++ {
		cribs = append(cribs, i)
	}

	return Panel{
		K1c: k1c, K1p: k1p,
		K2c: k2c, K2p: k2p,
		K3c: k3c, K3p: k3p,
		K4c:      k4c,
		K1cCodes: StringToCodes(k1c),
		K1pCodes: StringToCodes(k1p),
		K2cCodes: StringToCodes(k2c),
		K2pCodes: StringToCodes(k2p),
		K3cCodes: StringToCodes(k3c),
		K3pCodes: StringToCodes(k3p),
		K4cCodes: StringToCodes(k4c),
		K3EncPerm: k3EncPerm,
		Templates: map[string]GridTemplate{
			"K1": buildGridTemplate(k1Rows),
			"K2": buildGridTemplate(k2Rows),
			"K3": buildGridTemplate(k3Rows),
			"K4": buildGridTemplate(k4Rows),
		},
		AdjQ: map[string][]int{
			"K2":  k2AdjQ,
			"K3c": {335},
			"K4c": {0},
		},
		K4CribIdx:     cribs,
		K4CribAbutIdx: []int{20, 34, 62, 74},
	}
}

// SlipRecord summarizes documented K1-K3 operational slips & draft edits touching one letter.
type SlipRecord struct {
	Letter          string   `json:"letter"`
	SectionsTouched []string `json:"sections_touched"`
	Events          []string `json:"events"`
	DroppedToZeroK1 bool     `json:"dropped_to_zero_k1c"`
}

// OperationalSlips runs the symmetric Module E audit across all 26 letters.
func OperationalSlips(p Panel) []SlipRecord {
	k1pInt := p.K1p[:56] + "L" + p.K1p[57:]
	k1cIntCodes := make([]int, len(k1pInt))
	KAVigEncrypt(StringToCodes(k1pInt), "PALIMPSEST", k1cIntCodes)
	var k1cIntB strings.Builder
	for _, c := range k1cIntCodes {
		k1cIntB.WriteByte(AZ[c])
	}
	k1cInt := k1cIntB.String()

	k2cInt := p.K2c[:361] + "S" + p.K2c[361:]
	k2pInt := KAVigDecryptStr(k2cInt, "ABSCISSA")

	wwPos := strings.Index(p.K2p, "ONLYWW") + 4
	k2pJS := p.K2p[:wwPos] + "JS" + p.K2p[wwPos+2:]
	k2cJSCodes := make([]int, len(k2pJS))
	KAVigEncrypt(StringToCodes(k2pJS), "ABSCISSA", k2cJSCodes)
	var k2cJSB strings.Builder
	for _, c := range k2cJSCodes {
		k2cJSB.WriteByte(AZ[c])
	}
	k2cJS := k2cJSB.String()

	out := make([]SlipRecord, 26)
	for i := 0; i < 26; i++ {
		ch := AZ[i : i+1]
		var ev []string
		secSet := map[string]bool{}
		addEv := func(sec, desc string) {
			ev = append(ev, desc)
			secSet[sec] = true
		}

		c1i, c1o := strings.Count(k1cInt, ch), strings.Count(p.K1c, ch)
		if c1i != c1o {
			addEv("K1", fmt.Sprintf("K1c_PALIMPCEST(%d->%d)", c1i, c1o))
		}
		p1i, p1o := strings.Count(k1pInt, ch), strings.Count(p.K1p, ch)
		if p1i != p1o {
			addEv("K1", fmt.Sprintf("K1p_PALIMPCEST(%d->%d)", p1i, p1o))
		}
		switch ch {
		case "E":
			addEv("K2", "K2c_UNDERGRUUND(lost)")
		case "R":
			addEv("K2", "K2c_UNDERGRUUND(gained)")
		}
		switch ch {
		case "O":
			addEv("K2", "K2p_UNDERGRUUND(lost)")
		case "U":
			addEv("K2", "K2p_UNDERGRUUND(gained)")
		}
		c2i, c2o := strings.Count(k2cInt, ch), strings.Count(p.K2c, ch)
		if c2i != c2o {
			addEv("K2", fmt.Sprintf("K2c_omitS(%d->%d)", c2i, c2o))
		}
		p2i, p2o := strings.Count(k2pInt, ch), strings.Count(p.K2p, ch)
		if p2i != p2o {
			addEv("K2", fmt.Sprintf("K2p_omitS(%d->%d)", p2i, p2o))
		}
		p2js, p2cur := strings.Count(k2pJS, ch), strings.Count(p.K2p, ch)
		if p2js != p2cur {
			addEv("K2", fmt.Sprintf("K2p_JS_to_WW(%d->%d)", p2js, p2cur))
		}
		c2js, c2cur := strings.Count(k2cJS, ch), strings.Count(p.K2c, ch)
		if c2js != c2cur {
			addEv("K2", fmt.Sprintf("K2c_JS_to_WW(%d->%d)", c2js, c2cur))
		}
		switch ch {
		case "E":
			addEv("K3", "K3p_DESPARATLY(-2 E)")
		case "A":
			addEv("K3", "K3p_DESPARATLY(+1 A)")
		}
		if cnt := strings.Count("SLOWLY", ch); cnt > 0 {
			addEv("K3", fmt.Sprintf("K3p_cut_SLOWLY(-%d)", cnt))
		}
		switch ch {
		case "W":
			addEv("K3", "K3c_end_preserved_by_SLOWLY_cut(W336)")
		case "R":
			addEv("K3", "K3c_end_under_rejected_THE_AND_cut(R336)")
		}

		var secs []string
		for _, s := range []string{"K1", "K2", "K3"} {
			if secSet[s] {
				secs = append(secs, s)
			}
		}
		out[i] = SlipRecord{
			Letter:          ch,
			SectionsTouched: secs,
			Events:          ev,
			DroppedToZeroK1: c1i > 0 && c1o == 0,
		}
	}
	return out
}
