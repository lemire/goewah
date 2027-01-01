package goewah

import (
	"iter"
	"math/bits"
	"slices"
	"strconv"
	"strings"
)

// Word is the type of the words of a bitmap: it selects the 32-bit or the
// 64-bit format.
type Word interface{ uint32 | uint64 }

// Bitmap is a compressed set of nonnegative integers. The zero value is an
// empty bitmap, ready to use.
//
// A bitmap can be read by several goroutines at once, as long as none of them
// modifies it.
type Bitmap[W Word] struct {
	// buf is a sequence of markers, each followed by its literal words. It is
	// always packed (see the package documentation). It may be nil if size is 0.
	buf  []W
	last int // position of the last marker in buf
	size int // number of bits
}

// Bitmap32 is a bitmap in the 32-bit format.
type Bitmap32 = Bitmap[uint32]

// Bitmap64 is a bitmap in the 64-bit format.
type Bitmap64 = Bitmap[uint64]

// New32 returns a bitmap in the 32-bit format containing the given values.
func New32(values ...int) *Bitmap32 { return newBitmap[uint32](values) }

// New64 returns a bitmap in the 64-bit format containing the given values.
func New64(values ...int) *Bitmap64 { return newBitmap[uint64](values) }

func newBitmap[W Word](values []int) *Bitmap[W] {
	if !slices.IsSorted(values) {
		values = slices.Sorted(slices.Values(values)) // appending is faster
	}
	b := new(Bitmap[W])
	for _, v := range values {
		b.Set(v)
	}
	return b
}

// Len returns the number of bits in the bitmap, whether they are set or not.
// Values in the bitmap are smaller than Len.
func (b *Bitmap[W]) Len() int { return b.size }

// SizeInBytes returns the number of bytes used by the compressed words.
func (b *Bitmap[W]) SizeInBytes() int { return len(b.buf) * wordBits[W]() / 8 }

// Clone returns a copy of the bitmap.
func (b *Bitmap[W]) Clone() *Bitmap[W] {
	return &Bitmap[W]{buf: slices.Clone(b.buf), last: b.last, size: b.size}
}

// Count returns the number of values in the bitmap.
func (b *Bitmap[W]) Count() int {
	count := 0
	for pos := 0; pos < len(b.buf); {
		bit, run, lits := decode(b.buf[pos])
		if bit {
			count += int(run) * wordBits[W]()
		}
		for _, w := range b.buf[pos+1 : pos+1+lits] {
			count += bits.OnesCount64(uint64(w))
		}
		pos += 1 + lits
	}
	return count
}

// IsEmpty reports whether the bitmap contains no value.
func (b *Bitmap[W]) IsEmpty() bool {
	for range b.All() {
		return false
	}
	return true
}

// Contains reports whether i is in the bitmap. Its running time depends on the
// compressed size of the bitmap: use All to visit many values.
func (b *Bitmap[W]) Contains(i int) bool {
	if i < 0 || i >= b.size {
		return false
	}
	_, pos, k := b.locate(i)
	bit, run, _ := decode(b.buf[pos])
	if uint64(k) < run {
		return bit
	}
	return b.buf[pos+1+k-int(run)]>>(i%wordBits[W]())&1 != 0
}

// All returns an iterator over the values, in increasing order.
func (b *Bitmap[W]) All() iter.Seq[int] {
	return func(yield func(int) bool) {
		base := 0
		for pos := 0; pos < len(b.buf); {
			bit, run, lits := decode(b.buf[pos])
			end := base + int(run)*wordBits[W]()
			if bit {
				for ; base < end; base++ {
					if !yield(base) {
						return
					}
				}
			}
			base = end
			for _, w := range b.buf[pos+1 : pos+1+lits] {
				for ; w != 0; w &= w - 1 {
					if !yield(base + bits.TrailingZeros64(uint64(w))) {
						return
					}
				}
				base += wordBits[W]()
			}
			pos += 1 + lits
		}
	}
}

// Equal reports whether both bitmaps contain the same values, even if their
// lengths differ.
func (b *Bitmap[W]) Equal(other *Bitmap[W]) bool {
	if b.size == other.size {
		return b.size == 0 || slices.Equal(b.buf, other.buf) // both are packed
	}
	return b.Xor(other).IsEmpty()
}

// String returns the values between braces, such as {1,2,3}.
func (b *Bitmap[W]) String() string {
	var s strings.Builder
	s.WriteByte('{')
	for v := range b.All() {
		if s.Len() > 1 {
			s.WriteByte(',')
		}
		s.WriteString(strconv.Itoa(v))
	}
	s.WriteByte('}')
	return s.String()
}

// Set adds i to the bitmap, and extends the bitmap if needed. Adding values in
// increasing order takes constant time per value. It panics if i is negative.
func (b *Bitmap[W]) Set(i int) {
	if i < 0 {
		panic("goewah: negative value")
	}
	if i < b.size {
		b.update(i, true)
		return
	}
	n := wordBits[W]()
	if words := b.words(); i/n >= words {
		b.init()
		b.packLast() // the last word is now complete
		b.addRun(false, uint64(i/n-words))
		b.addLiteral(1 << (i % n))
	} else {
		b.buf[len(b.buf)-1] |= 1 << (i % n)
	}
	b.size = i + 1
	if b.size%n == 0 {
		b.packLast()
	}
}

// Clear removes i from the bitmap, if it is there.
func (b *Bitmap[W]) Clear(i int) {
	if i >= 0 && i < b.size {
		b.update(i, false)
	}
}

// Extend appends bits equal to v until the bitmap has the given length. It does
// nothing if the bitmap is already that long.
func (b *Bitmap[W]) Extend(length int, v bool) {
	if length <= b.size {
		return
	}
	b.init()
	n := wordBits[W]()
	if used := b.size % n; used != 0 { // fill the last word
		k := min(n-used, length-b.size)
		if v {
			b.buf[len(b.buf)-1] |= lowBits[W](k) << used
		}
		b.size += k
		if b.size%n == 0 {
			b.packLast()
		}
	}
	if b.size < length {
		b.addRun(v, uint64(length/n-b.size/n))
		if used := length % n; used != 0 {
			var w W
			if v {
				w = lowBits[W](used)
			}
			b.addLiteral(w)
		}
		b.size = length
	}
}

// locate returns the position of the marker of bit i, that of the previous
// marker (or -1), and the index of the word among those of the marker.
func (b *Bitmap[W]) locate(i int) (prev, pos, k int) {
	prev, k = -1, i/wordBits[W]()
	for {
		_, run, lits := decode(b.buf[pos])
		if uint64(k) < run+uint64(lits) {
			return prev, pos, k
		}
		k -= int(run) + lits
		prev, pos = pos, pos+1+lits
	}
}

// update changes a bit of the bitmap.
func (b *Bitmap[W]) update(i int, v bool) {
	prev, pos, k := b.locate(i)
	bit, run, _ := decode(b.buf[pos])
	mask := W(1) << (i % wordBits[W]())
	if uint64(k) < run {
		if bit == v {
			return
		}
		b.replace(prev, pos, k, fill[W](bit)^mask)
		return
	}
	at := pos + 1 + k - int(run)
	w := b.buf[at] &^ mask
	if v {
		w |= mask
	}
	partial := at == len(b.buf)-1 && b.size%wordBits[W]() != 0
	if !isClean(w) || partial {
		b.buf[at] = w
		return
	}
	b.replace(prev, pos, k, w)
}

// replace sets word k of the marker at pos to w, where k counts the words of
// the run and the literal words. The word moves from a run to a literal, or the
// other way around, so we rewrite the markers that are affected: this one, the
// previous one if the word is the first, and the next ones as long as they can
// be merged.
func (b *Bitmap[W]) replace(prev, pos, k int, w W) {
	var p Bitmap[W]
	p.init()
	start := pos
	if k == 0 && prev >= 0 {
		start = prev
		p.addMarker(b.buf[prev:pos])
	}
	bit, run, lits := decode(b.buf[pos])
	end := pos + 1 + lits
	literals := b.buf[pos+1 : end]
	if uint64(k) < run {
		p.addRun(bit, uint64(k))
		p.addWord(w)
		p.addRun(bit, run-uint64(k)-1)
		p.addLiterals(literals)
	} else {
		j := k - int(run)
		p.addRun(bit, run)
		p.addLiterals(literals[:j])
		p.addWord(w)
		p.addLiterals(literals[j+1:])
	}
	for end < len(b.buf) && p.canExtendWith(b.buf[end]) {
		_, _, lits := decode(b.buf[end])
		p.addMarker(b.buf[end : end+1+lits])
		end += 1 + lits
	}
	if end == len(b.buf) {
		b.last = start + p.last
	} else {
		b.last += len(p.buf) - (end - start)
	}
	b.buf = slices.Replace(b.buf, start, end, p.buf...)
}
