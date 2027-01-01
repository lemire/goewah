package goewah

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"os"
	"slices"
	"strconv"
	"testing"
)

// run32and64 runs a test for both formats.
func run32and64(t *testing.T, test32, test64 func(*testing.T)) {
	t.Run("32", test32)
	t.Run("64", test64)
}

// check verifies that the bitmap has the expected bits, and that it is the
// canonical bitmap for these bits.
func check[W Word](t *testing.T, b *Bitmap[W], bits []bool) {
	t.Helper()
	if b.Len() != len(bits) {
		t.Fatalf("length is %d, expected %d", b.Len(), len(bits))
	}
	var values []int
	for i, v := range bits {
		if v {
			values = append(values, i)
		}
	}
	if got := slices.Collect(b.All()); !slices.Equal(got, values) {
		t.Fatalf("got %v, expected %v", got, values)
	}
	if b.Count() != len(values) || b.IsEmpty() != (len(values) == 0) {
		t.Fatalf("wrong count %d, expected %d", b.Count(), len(values))
	}
	want := canonical[W](bits)
	if len(bits) == 0 && len(b.buf) == 0 {
		return
	}
	if !slices.Equal(b.buf, want.buf) || b.last != want.last {
		t.Fatalf("not canonical: %x, expected %x", b.buf, want.buf)
	}
	if !b.Equal(want) || !want.Equal(b) {
		t.Fatal("not equal to the canonical bitmap")
	}
}

// canonical follows the algorithm of the specification, word by word.
func canonical[W Word](bits []bool) *Bitmap[W] {
	n := wordBits[W]()
	var markers []Bitmap[W] // one marker each, with size as the run length
	for start := 0; start < len(bits); start += n {
		var w W
		end := min(start+n, len(bits))
		for i := start; i < end; i++ {
			if bits[i] {
				w |= 1 << (i - start)
			}
		}
		k := len(markers) - 1
		if end-start == n && (w == 0 || w == ^W(0)) {
			if k < 0 || len(markers[k].buf) > 0 || W(markers[k].last) != w&1 || uint64(markers[k].size) == maxRun[W]() {
				markers = append(markers, Bitmap[W]{last: int(w & 1)})
				k++
			}
			markers[k].size++
		} else {
			if k < 0 || len(markers[k].buf) == maxLiterals[W]() {
				markers = append(markers, Bitmap[W]{})
				k++
			}
			markers[k].buf = append(markers[k].buf, w)
		}
	}
	b := &Bitmap[W]{size: len(bits)}
	for _, m := range markers {
		b.last = len(b.buf)
		b.buf = append(b.buf, W(m.last)|W(m.size)<<1|W(len(m.buf))<<(n/2+1))
		b.buf = append(b.buf, m.buf...)
	}
	if len(markers) == 0 {
		b.buf = []W{0}
	}
	return b
}

// grow appends random bits to a bitmap.
func grow[W Word](r *rand.Rand, b *Bitmap[W], bits []bool) []bool {
	n := wordBits[W]()
	set := func(i int) {
		b.Set(i)
		for len(bits) < i {
			bits = append(bits, false)
		}
		bits = append(bits, true)
	}
	switch r.IntN(4) {
	case 0:
		set(len(bits) + r.IntN(3*n))
	case 1:
		length, v := len(bits)+r.IntN(3)*n+r.IntN(n+6), r.IntN(2) == 0
		b.Extend(length, v)
		for len(bits) < length {
			bits = append(bits, v)
		}
	default:
		gap := 1 + r.IntN(2)*r.IntN(9)
		for range r.IntN(2 * n) {
			set(len(bits) + r.IntN(gap))
		}
	}
	return bits
}

func random[W Word](r *rand.Rand) (*Bitmap[W], []bool) {
	b, bits := new(Bitmap[W]), []bool(nil)
	for range r.IntN(8) {
		bits = grow(r, b, bits)
	}
	return b, bits
}

func combine(x, y []bool, op operation) []bool {
	z := make([]bool, max(len(x), len(y)))
	for i := range z {
		z[i] = op.bit(i < len(x) && x[i], i < len(y) && y[i])
	}
	return z
}

func apply[W Word](x, y *Bitmap[W], op operation) *Bitmap[W] {
	return []func(*Bitmap[W]) *Bitmap[W]{x.And, x.Or, x.Xor, x.AndNot}[op](y)
}

func TestRandom(t *testing.T) { run32and64(t, testRandom[uint32], testRandom[uint64]) }

func testRandom[W Word](t *testing.T) {
	for seed := range uint64(4000) {
		r := rand.New(rand.NewPCG(seed, 0))
		b, bits := random[W](r)
		check(t, b, bits)
		for range 8 {
			switch k := r.IntN(8); k {
			case 0, 1, 2, 3:
				other, otherBits := random[W](r)
				before := b.Clone()
				result := apply(b, other, operation(k))
				common := slices.Contains(combine(bits, otherBits, and), true)
				if b.Intersects(other) != common || other.Intersects(b) != common {
					t.Fatalf("seed %d: Intersects should be %v", seed, common)
				}
				if same := !slices.Contains(combine(bits, otherBits, xor), true); b.Equal(other) != same {
					t.Fatalf("seed %d: Equal should be %v", seed, same)
				}
				check(t, b, bits) // the inputs do not change
				check(t, other, otherBits)
				if !b.Equal(before) {
					t.Fatal("the input changed")
				}
				b, bits = result, combine(bits, otherBits, operation(k))
			case 4:
				b = b.Not()
				for i := range bits {
					bits[i] = !bits[i]
				}
			case 5:
				bits = grow(r, b, bits)
			default: // change values in place, often the whole word
				if len(bits) == 0 {
					continue
				}
				n := wordBits[W]()
				start, v, keep := r.IntN(len(bits))/n*n, r.IntN(2) == 0, r.IntN(2*n)
				for _, k := range r.Perm(n) {
					if i := start + k; i < len(bits) && k != keep {
						if bits[i] = v; v {
							b.Set(i)
						} else {
							b.Clear(i)
						}
						if b.Contains(i) != v {
							t.Fatalf("seed %d: wrong value at %d", seed, i)
						}
					}
				}
			}
			check(t, b, bits)
		}
		for i, v := range bits {
			if b.Contains(i) != v {
				t.Fatalf("seed %d: Contains(%d) should be %v", seed, i, v)
			}
		}
	}
}

// TestFullMarkers uses runs and blocks of literals that do not fit in a marker
// of the 32-bit format.
func TestFullMarkers(t *testing.T) {
	block := func(r *rand.Rand, b *Bitmap32, bits []bool) []bool {
		words := []int{0, 1, 2, 32766, 32767, 32768, 65534, 65535, 65536, 65537}[r.IntN(10)]
		kind := r.IntN(3)
		for range words {
			if kind == 2 {
				b.Set(len(bits) + 1)
				b.Extend(len(bits)+32, false)
				bits = append(bits, false, true)
				bits = append(bits, make([]bool, 30)...)
			} else {
				b.Extend(len(bits)+32, kind == 1)
				for range 32 {
					bits = append(bits, kind == 1)
				}
			}
		}
		return bits
	}
	for seed := range uint64(12) {
		r := rand.New(rand.NewPCG(seed, 1))
		var bitmaps [2]Bitmap32
		var bits [2][]bool
		for k := range bitmaps {
			for range 3 {
				bits[k] = block(r, &bitmaps[k], bits[k])
			}
			check(t, &bitmaps[k], bits[k])
		}
		op := operation(r.IntN(4))
		b, all := apply(&bitmaps[0], &bitmaps[1], op), combine(bits[0], bits[1], op)
		check(t, b, all)
		// change words around the limits
		for _, word := range []int{0, 32766, 32767, 32768, 65534, 65535, 65536, len(all)/32 - 1} {
			if word < 0 || (word+1)*32 > len(all) {
				continue
			}
			for _, v := range []bool{true, false} {
				for i := word * 32; i < (word+1)*32; i++ {
					if all[i] = v; v {
						b.Set(i)
					} else {
						b.Clear(i)
					}
				}
				check(t, b, all)
			}
		}
		check(t, b.Not().Not(), all)
	}
}

func TestVectors(t *testing.T) { run32and64(t, testVectors[uint32], testVectors[uint64]) }

// testVectors uses the vectors from https://github.com/lemire/ewah_format.
func testVectors[W Word](t *testing.T) {
	data, err := os.ReadFile(fmt.Sprintf("testdata/ewah%d.json", wordBits[W]()))
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Vectors []struct {
			Name  string
			Size  int
			Ones  [][2]int
			Words []string
		}
	}
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatal(err)
	}
	if len(file.Vectors) == 0 {
		t.Fatal("no vectors")
	}
	for _, v := range file.Vectors {
		var b Bitmap[W]
		b.init()
		for _, r := range v.Ones {
			b.Extend(r[0], false)
			b.Extend(r[1], true)
		}
		b.Extend(v.Size, false)
		var words []W
		for _, s := range v.Words {
			w, err := strconv.ParseUint(s, 0, wordBits[W]())
			if err != nil {
				t.Fatal(err)
			}
			words = append(words, W(w))
		}
		if b.size != v.Size || !slices.Equal(b.buf, words) {
			t.Errorf("%s: got %x, expected %x", v.Name, b.buf, words)
		}
	}
}

func TestZeroValue(t *testing.T) {
	var a, b Bitmap64
	if !a.IsEmpty() || a.Count() != 0 || a.Len() != 0 || a.Contains(0) || a.String() != "{}" {
		t.Error("the zero value should be empty")
	}
	if !a.Equal(&b) || !a.Or(&b).Equal(&a) || !a.Not().IsEmpty() || a.Intersects(&b) {
		t.Error("wrong result with empty bitmaps")
	}
	a.Clear(3)
	a.Set(3)
	if !a.Or(&b).Equal(New64(3)) || !b.Xor(&a).Equal(New64(3)) || !a.And(&b).IsEmpty() {
		t.Error("wrong result with one empty bitmap")
	}
}

func TestNew(t *testing.T) {
	if s := New32(5, 1, 100, 5).String(); s != "{1,5,100}" {
		t.Error(s)
	}
	defer func() {
		if recover() == nil {
			t.Error("negative values should panic")
		}
	}()
	New64(-1)
}

func TestHugeValue(t *testing.T) {
	const big = 1 << 30
	b := New64(1, big)
	if !b.Contains(big) || b.Contains(big-1) || b.Count() != 2 || b.SizeInBytes() > 64 {
		t.Error("wrong result with a large value")
	}
}
