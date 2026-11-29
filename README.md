<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/logo/lockup-dark.png">
    <img alt="K4nundrum: a K4 monogram whose 4 ends in a small red square, like a stop, beside the name K4nundrum and the line A toolkit for Kryptos K4" src="assets/logo/lockup.png" width="640">
  </picture>
</p>

# K4nundrum

## About the Project

The [“Kryptos” sculpture](https://en.wikipedia.org/wiki/Kryptos), dedicated in 1990 by its creator Jim Sanborn, contains four encoded messages. Cryptography enthusiasts have successfully decoded three of them. However, the elusive fourth ciphertext, K4, remains undeciphered, presenting a fascinating challenge to the global community of cryptanalysts.

It remains one of the most famous unsolved codes.

The purpose of K4nundrum is to explore a hypothesis: what if K4 was a combination of several text segments combined with a letter not mapped to the plaintext?

K4nundrum uses letters as separators to split K4 into groups of text segments and assesses their similarities. Its main contribution is to have identified that, as far as K4 is concerned, the letter ‘W’ could act as a separator that generates two groups with the same letter frequency distribution shapes (assigned to different letters).

![K4 groups](./K4_groups.png "K4 groups")

These findings are detailed in this blog post: *[A Fresh Perspective on Kryptos K4, the Decades-Old Unsolved Code](https://guyomel.hashnode.dev/a-fresh-perspective-on-kryptos-k4)*.

The split of K4 on the letter W was already described in April 2016 on Puzzling Stack Exchange, in an [answer by "Bobson"](https://puzzling.stackexchange.com/questions/25931/unsolved-mysteries-kryptos/30772#30772) crediting "void solid" and "dankuda" of the Kryptos Yahoo group.

Contributions are welcomed (`CONTRIBUTING.md`).

## Usage

### Analyze K4

Assuming that Go is installed on your system (if not: [how to install Go](https://go.dev/doc/install)), run:

```
$ go run ./...
```

This command analyzes the original K4.

Expected output:

```
> OBKRUOXOGHULBSOLIFBBWFLRVQQPRNGKSSOTWTQSJQSSEKZZWATJKLUDIAWINFBNYPVTTMZFPKWGDKZXTJCDIGKUHUAUEKCAR
  Separator: W

  Group 1:	INFBNYPVTTMZFPK OBKRUOXOGHULBSOLIFBB TQSJQSSEKZZ 
  Letter Freq.:	B:5  S:4  O:4  T:3  K:3  Z:3  F:3  U:2  I:2  Q:2  L:2  N:2  P:2  H:1  J:1  V:1  M:1  X:1  Y:1  R:1  G:1  E:1  

  Group 2:	ATJKLUDIA FLRVQQPRNGKSSOT GDKZXTJCDIGKUHUAUEKCAR 
  Letter Freq.:	K:5  U:4  A:4  R:3  D:3  T:3  G:3  C:2  S:2  Q:2  J:2  I:2  L:2  H:1  V:1  Z:1  F:1  E:1  O:1  X:1  P:1  N:1

  Rectangle:	rows of 19 (5 rows): W at (2,2) (2,18) (4,2) (4,18); center mark at (3,11)

Analysis Completed.
Same shapes:	1
K4-like:	1
K4-like+rect.:	1
```

The order of letters with the same frequency may vary from one run to another.

### The W-Rectangle Hypothesis

K4 has 97 letters and five of them are W. Written in rows of 19 letters, K4 fills five complete rows and leaves two letters (`AR`). In this grid, four of the five W's stand on mirror-symmetric cells: one cell in from each of the four corners (rows 2 and 4, columns 2 and 18). The fifth W stands one cell right of the center of the grid (row 3, column 11). K4nundrum describes this pattern; it makes no claim about whether it is deliberate.

```
 1  O B K R U O X O G H U L B S O L I F B
 2  B W F L R V Q Q P R N G K S S O T W T
 3  Q S J Q S S E K Z Z W A T J K L U D I
 4  A W I N F B N Y P V T T M Z F P K W G
 5  D K Z X T J C D I G K U H U A U E K C
    A R
```

A "symmetric rectangle" is a set of four occurrences of a letter that stand on the four mirror images of one cell (left-right and top-bottom) in the grid obtained by writing the text in rows of a given width (3 to 48 letters, at least 2 complete rows; the middle row and column cannot be part of one). K4 has a symmetric rectangle for the letter W only, and at one width only (19).

#### Find the Rectangles

```
$ go run ./... --rectangle
```

This prints, for the analyzed ciphertext (K4 by default, or the one given with `--ciphertext`), every letter that forms at least one symmetric rectangle, then exits:

```
> OBKRUOXOGHULBSOLIFBBWFLRVQQPRNGKSSOTWTQSJQSSEKZZWATJKLUDIAWINFBNYPVTTMZFPKWGDKZXTJCDIGKUHUAUEKCAR
  Separator: W

  Rectangle:	rows of 19 (5 rows): W at (2,2) (2,18) (4,2) (4,18); center mark at (3,11)

```

The regular analysis also prints the rectangles of a separator after its groups.

#### Exact Statistics

```
$ go run ./... --rectangle-stats
```

This counts every possible placement of five separators among the letters of the analyzed text (97 for K4; texts longer than 160 letters are refused) and compares the counts with the pattern of K4. The percentages are exact counts over all placements, not estimates:

```
Exact statistics: 5 separators placed at random among 97 positions

                                                        placements        share        1 in
All placements                                          64,446,024
Alternating groups of equal size (2024 pattern)          1,272,384      1.9743%          51
  with no doublet and segments of 3+ letters               549,081      0.8520%         117
W rectangle (outer separators on mirror cells)              26,734      0.0415%       2,411
  with the middle separator next to the grid center          1,754      0.0027%      36,742
  with corners one cell in from the grid's corners             775      0.0012%      83,156
2024 pattern and W rectangle together                          650      0.0010%      99,148
W rectangle among placements with the 2024 pattern 650 / 1,272,384      0.0511%       1,958
  with no doublet and segments of 3+ letters         347 / 549,081      0.0632%       1,582

K4, separator W (positions 21, 37, 49, 59, 75): 2024 pattern yes; W rectangle yes, rows of 19; center mark yes; inset corners yes
```

Here, the rectangle is formed by the four outer separators (the 1st, 2nd, 4th and 5th); the middle one is the candidate center mark. The last two lines are conditional: among the placements that already show the 2024 pattern, about 1 in 1,958 also forms a rectangle (1 in 1,582 when segments shorter than 3 letters are excluded, as K4nundrum does for K4-like groups).

#### Simulating the Rectangle

```
$ go run ./... --sim --rectangle
```

This is a fast simulation: pseudo-K4s are generated by all the workers in parallel (`--workers`) and only the rectangle metrics are recorded. The full groups analysis (every permutation of the segments, for every letter) is skipped; instead, each letter that forms a rectangle is checked directly as a separator: alternating groups are fixed by their number, so whether the letter splits the pseudo-K4 into K4-like groups needs no permutation (a test checks that both methods agree). The simulation counts random 97-letter strings, in which any of the 26 letters can form a rectangle. The following metrics are added to `stats.txt` (they are also recorded by `--sim`, once per pseudo-K4):

* `Symmetric rectangle`: at least one letter forms a symmetric rectangle (any width),
* `Rectangle, 5+ rows`: at least one rectangle has 5 rows or more,
* `Rectangle + center`: at least one rectangle has a center mark,
* `Rectangle, inset`: at least one rectangle has a center mark and corners one cell in from the corners of the grid (the shape observed in K4),
* `K4-like + rectangle`: one letter both splits the pseudo-K4 into K4-like groups and forms a symmetric rectangle (W does both in K4),
* `K4-like + K4 shape`: the same, and that rectangle has a center mark and corners one cell in from the corners of the grid (the whole pattern observed in K4).

Sample `stats.txt` from a run of 15 minutes (8 workers) that covered 119,362,780 pseudo-K4s:

```
Same distribution shapes 	0.00%	         0/119362780
Groups length > 2        	0.00%	         0/119362780
Alternating groups       	0.00%	         0/119362780
K4-like groups           	0.00%	         0/119362780
Symmetric rectangle      	4.616197%	   5510021/119362780
Rectangle, 5+ rows       	1.857627%	   2217315/119362780
Rectangle + center       	0.372138%	    444194/119362780
Rectangle, inset         	0.009990%	     11924/119362780
K4-like + rectangle      	0.000041%	        49/119362780
K4-like + K4 shape       	0.000000%	         0/119362780
```

In other words, in a purely random 97-letter text, some letter both splits the text into K4-like groups and forms a symmetric rectangle about once in 2.4 million texts; with the whole K4 shape (center mark and inset corners), it did not happen once in these 119 million texts.

(The first four lines are zero because the groups analysis is skipped in this mode.)

### Run a Simulation

For statistical purposes, K4nundrum can also process random strings consisting of 97 uppercase letters (“pseudo-K4s”).

```
$ go run ./... --sim
```

When this mode is enabled, a file named `stats.txt`, generated in its root directory, is regularly updated. It keeps track of the following metrics:

* `Same distribution shapes`: identical letter frequency distribution shapes,
* `Groups length > 2`: appropriately sized group sizes (excluding groups with 1 or 2 characters),
* `Alternating groups`: groups that are alternating in the pseudo-K4s (example: `A|B|C|A|B|C|A|B|C`),
* `K4-like groups`: groups having all of the above characteristics, corresponding to K4-like groups (strings characterized by a pattern observed with K4),
* `Symmetric rectangle`, `Rectangle, 5+ rows`, `Rectangle + center`, `Rectangle, inset`, `K4-like + rectangle` and `K4-like + K4 shape`: the rectangle metrics (see [The W-Rectangle Hypothesis](#the-w-rectangle-hypothesis)).

The analyses run in parallel. The number of parallel workers (set to 20 by default) can be defined using the `--workers {{number}}` option.

`^C` terminates the simulation.

#### Statistics on the Generation of ~1 Million Pseudo-K4s

Here are some statistics from a simulation that generated and analyzed about 1 million pseudo-K4s in March 2024:

```
Same distribution shapes  1.74%	     17961/1031972
Groups length > 2         0.57%	      5923/1031972
Alternating groups        0.07%	       671/1031972
K4-like groups            0.04%	       458/1031972
```

### 26-Letter "Special Treatment" & Forking-Paths Audit (K1–K4)

To test the claim that `W` receives special treatment across all four passages of *Kryptos* — missing from K1, a 2D shape in K2, an end position in K3, and spacing in K4 — without picking `W` first or switching criteria post hoc, K4nundrum includes a symmetric, letter-blind audit across all 26 letters (`A–Z`) and all four passages (`K1–K4`):

```
$ go run ./... --alphabet-stats
```

Every letter is evaluated identically across four fixed categories:

* **Category A (Count / Absence):** unusually low or high count (including absence).
* **Category B (2D Geometry & Shapes):** axis-parallel rectangles (`B_RECT`), collinear triples/fours (`B_AP3`, `B_LINE4`), half-turn and mirror symmetries (`B_SYMC`, `B_SYMV`, `B_SYMH`), parallelograms (`B_PG`) on the strictly shape-neutral menu (`Menu S`), plus named visual motifs (`B_ZIG5`, `B_WAVE5`, `B_X5`, `B_RECT3`, `B_CROSS5`, `B_DIAMOND4`) on the full menu (`Menu M`), evaluated on engraved rows (`K1–K4`) and K3's mechanical rotation grids (`w = 8, 14, 24, 31, 42`).
* **Category C (Boundary / Landmark Positions):** section endpoints, exact center and median-at-center, `?`-adjacent cells, row margins, and (on `Menu M`) K4 official-crib avoidance and abutment.
* **Category D (1D Spacing, Symmetry & Partitioning):** gap regularity, tightest span, 1D mirror symmetry, width-blind doubly symmetric rectangles (`D_SYMW` across all widths `5..48` without hardcoding `19`), half-splits, and alternating-group balance (`Menu S`), plus exact equal-shape alternating splits (`D_SEP_EQ`), near-shape distance (`D_SEP_L1`), and opening/interior mirror gap frames (`D_F3S`, `D_F3A`) on `Menu M`.

Within each section and letter, the minimum raw p-value across the menu is empirically calibrated into a within-section `p_cal` (paying the exact forking-paths tax), then combined across sections via Fisher's statistic and `MAXP` (requiring every section to be unusual), reporting both single-letter `p_s` and the exact 26-letter family-wise error rate (`FWER26`).

By default, `--alphabet-stats` generates `5,000` synthetic Kryptos sculptures (`--draws 5000`, `--seed 20261129`) from a built-in English bigram Markov model passed through the exact `PALIMPSEST`, `ABSCISSA`, and K3 double-rotation ciphers (plus uniform and count-shuffled K4 nulls), alongside `5,000` count-conditioned permutations per layer (`Null P`). For high-resolution runs (`--draws > 10000`, such as `--draws 1000000`), K4nundrum automatically switches to an `O(1)`-memory 3-stage split-sample streaming engine (`100,000` disjoint draws to freeze raw CDFs, `100,000` disjoint draws to calibrate within-section `p_cal`, and `N` completely independent out-of-sample draws for exact exchangeable `p_s` and `FWER26` down to `1 / (N + 1)`). You can pass your own plain-text English corpus file or a `corpus_v2` directory with `--corpus <path>`, and emit machine-readable JSON with `--json`:

```
$ go run ./... --alphabet-stats --draws 5000 --seed 20261129
$ go run ./... --alphabet-stats --draws 1000000 --seed 20261129 --workers 8
$ go run ./... --alphabet-stats --corpus /path/to/english.txt --json > audit.json
```

Sample summary (`1,000,000` draws, 3-stage streaming `ref=100000+100000, eval=1000000`, seed `20261129`, built-in English bigram model):

```
K1c (PALIMPSEST) absence probabilities: O=29.25%, C=12.11%, W=11.94% (mean 2.701 letters absent; >=3 in 53.76%)

Mode                        W rnk   FISHER     p_s(W)     FWER26  #1 (FWER26)      W MAXP (FWER)       C rnk  O rnk
----------------------------------------------------------------------------------------------------------------
fixed_ABCD (Menu M)         # 1      42.82   0.000001   0.000004  W (0.000004)     # 1 0.219 (0.032487)  #19    #11
fixed_ABCD (Menu S)         # 1      24.53   0.000963   0.026235  W (0.026235)     # 1 0.219 (0.032181)  #18    #11
best24_perm (Menu M)        # 1      42.82   0.000008   0.000100  W (0.000100)     # 1 0.219 (0.444991)  #17    #13
best24_perm (Menu S)        # 2      24.53   0.011209   0.245528  Q (0.178574)     # 1 0.219 (0.420847)  #17    #10
menu_M_both (K1-K4)         # 1      35.70   0.000008   0.000206  W (0.000206)     # 4 0.551 (0.883624)  #18    #14
menu_M minus ZIG5 (K1-K4)   # 1      25.04   0.001282   0.030613  W (0.030613)     # 4 0.551 (0.883299)  #18    #14
menu_S_both (K1-K4)         # 2      16.02   0.039158   0.638409  Q (0.069823)     # 4 0.551 (0.869933)  #18    #13
Leave-K4-Out K1-K3 (M)      # 1      18.34   0.004906   0.116884  W (0.116884)     # 6 0.551 (0.986630)  #13    #21
Leave-K4-Out K1-K3 (S)      #11       6.41   0.369534   0.999990  Q (0.126190)     # 6 0.551 (0.986114)  #14    #18
K1-K3 minus ZIG5 (M)        #10       7.68   0.254609   0.999480  Q (0.139852)     # 6 0.551 (0.986546)  #13    #20
K1+K3 only (Menu M)         # 9       4.94   0.286167   0.999845  Q (0.054598)     # 9 0.551 (0.999857)  #10    #18
```

In short: `C` (`#18`, `FWER26 = 1.000000`) and `O` (`#14`, `FWER26 = 1.000000`) do not support comparable four-section stories, and `W` ranks `#1` cleanly on the full menu (`FWER26 = 0.000206` under `Null G_unif`, `0.000628` under `Null G_shuf`, `0.000498` under `Null P`) when Fisher's sum combines **K4** (`D_SEP_EQ`, `p_cal = 0.00017`, `48.6%` of score) and **K2** (`B_ZIG5`, `p_cal = 0.00123`, `37.5%` of score). However, **K1** (`p_cal = 0.55126`) and **K3** (`p_cal = 0.15338`) are ordinary after within-section calibration, `W` fails the all-four-sections conjunction (`MAXP` `FWER26 = 0.883624`), switching to strictly shape-neutral criteria (`Menu S`) drops `W` behind `Q` (`FWER26 = 0.638409`), and leaving out K4 (`K1–K3`) yields non-significant `FWER26 = 0.116884` on `Menu M` (collapsing to `#10–#11`, `FWER26 > 0.999`, without `B_ZIG5` or on `Menu S`).

### Analyze Custom Ciphertexts

K4nundrum can also analyze arbitrary ciphertexts, provided that they do not contain non-alphabetic characters:

```
$ go run ./... --ciphertext {{ciphertext}}
```
Example:

```
$ go run ./... --ciphertext QSWGVHEMUVHMGXLGRYYZRXCQLVXUVFGBELXRGYMESPXFNVQNYVPRK
```
