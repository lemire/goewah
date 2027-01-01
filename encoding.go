package goewah

// A marker has, from the least significant bit:
//   - the running bit (1 bit),
//   - the run length: a number of words equal to 0 or ~0 (half the bits),
//   - the number of literal words that follow the marker (the other bits).

// wordBits returns 32 or 64.
func wordBits[W Word]() int { return 32 << (uint64(^W(0)) >> 63) }

func maxRun[W Word]() uint64 { return 1<<(wordBits[W]()/2) - 1 }

func maxLiterals[W Word]() int { return 1<<(wordBits[W]()/2-1) - 1 }

func decode[W Word](marker W) (bit bool, run uint64, literals int) {
	half := wordBits[W]() / 2
	return marker&1 != 0, uint64(marker>>1) & maxRun[W](), int(marker >> (half + 1))
}

func encode[W Word](bit bool, run uint64, literals int) W {
	m := W(run)<<1 | W(literals)<<(wordBits[W]()/2+1)
	if bit {
		m |= 1
	}
	return m
}

// fill returns a word with all bits equal to v.
func fill[W Word](v bool) W {
	if v {
		return ^W(0)
	}
	return 0
}

// lowBits returns a word with its first n bits set, for n from 1 to the word size.
func lowBits[W Word](n int) W { return ^W(0) >> (wordBits[W]() - n) }

// isClean reports whether a word is 0 or ~0.
func isClean[W Word](w W) bool { return w+1 <= 1 }

// words returns the number of words, complete or not, before compression.
func (b *Bitmap[W]) words() int {
	n := wordBits[W]()
	return b.size/n + (b.size%n+n-1)/n
}

// The methods below append words to buf without changing size.

func (b *Bitmap[W]) init() {
	if len(b.buf) == 0 {
		b.buf = append(b.buf, 0)
	}
}

func (b *Bitmap[W]) newMarker() {
	b.last = len(b.buf)
	b.buf = append(b.buf, 0)
}

// addRun appends n words with all bits equal to bit.
func (b *Bitmap[W]) addRun(bit bool, n uint64) {
	for n > 0 {
		old, run, lits := decode(b.buf[b.last])
		if lits > 0 || run == maxRun[W]() || run > 0 && old != bit {
			b.newMarker()
			run = 0
		}
		k := min(n, maxRun[W]()-run)
		b.buf[b.last] = encode[W](bit, run+k, 0)
		n -= k
	}
}

// addLiteral appends a word as a literal, even if it is 0 or ~0.
func (b *Bitmap[W]) addLiteral(w W) {
	bit, run, lits := decode(b.buf[b.last])
	if lits == maxLiterals[W]() {
		b.newMarker()
		bit, run, lits = false, 0, 0
	}
	b.buf[b.last] = encode[W](bit, run, lits+1)
	b.buf = append(b.buf, w)
}

// addLiterals appends words as literals, even if some are 0 or ~0.
func (b *Bitmap[W]) addLiterals(words []W) { b.addFlipped(words, 0) }

// addFlipped appends each word, XORed with flip, as a literal.
func (b *Bitmap[W]) addFlipped(words []W, flip W) {
	for len(words) > 0 {
		bit, run, lits := decode(b.buf[b.last])
		if lits == maxLiterals[W]() {
			b.newMarker()
			bit, run, lits = false, 0, 0
		}
		k := min(len(words), maxLiterals[W]()-lits)
		b.buf[b.last] = encode[W](bit, run, lits+k)
		start := len(b.buf)
		b.buf = append(b.buf, words[:k]...)
		if flip != 0 {
			for i := start; i < len(b.buf); i++ {
				b.buf[i] ^= flip
			}
		}
		words = words[k:]
	}
}

// addWord appends a complete word.
func (b *Bitmap[W]) addWord(w W) {
	if isClean(w) {
		b.addRun(w != 0, 1)
	} else {
		b.addLiteral(w)
	}
}

// addMarker appends the words of a marker, given with its literals.
func (b *Bitmap[W]) addMarker(m []W) {
	bit, run, _ := decode(m[0])
	b.addRun(bit, run)
	b.addLiterals(m[1:])
}

// canExtendWith reports whether the first word described by the given marker
// could be stored with the last marker.
func (b *Bitmap[W]) canExtendWith(marker W) bool {
	bit, run, _ := decode(marker)
	lastBit, lastRun, lastLits := decode(b.buf[b.last])
	if run == 0 {
		return lastLits < maxLiterals[W]()
	}
	return lastLits == 0 && (lastRun == 0 || lastBit == bit && lastRun < maxRun[W]())
}

// packLast moves the last literal word to a run if it is 0 or ~0. It must only
// be called if the last word is complete.
func (b *Bitmap[W]) packLast() {
	bit, run, lits := decode(b.buf[b.last])
	end := len(b.buf) - 1
	if w := b.buf[end]; lits > 0 && isClean(w) {
		b.buf = b.buf[:end]
		b.buf[b.last] = encode[W](bit && run > 0, run, lits-1)
		b.addRun(w != 0, 1)
	}
}

// finish sets the size of a bitmap whose words have all been appended as if they
// were complete. A partial last word is made a literal, without its unused bits.
func (b *Bitmap[W]) finish(size int) {
	b.size = size
	used := size % wordBits[W]()
	if used == 0 {
		return
	}
	bit, run, lits := decode(b.buf[b.last])
	if lits > 0 {
		b.buf[len(b.buf)-1] &= lowBits[W](used)
		return
	}
	// The last word is in a run.
	if run > 1 {
		b.buf[b.last] = encode[W](bit, run-1, 0)
	} else if b.last == 0 {
		b.buf[0] = 0
	} else { // the marker is no longer needed
		end := b.last
		for pos := 0; pos < end; {
			b.last = pos
			_, _, lits := decode(b.buf[pos])
			pos += 1 + lits
		}
		b.buf = b.buf[:end]
	}
	b.addLiteral(fill[W](bit) & lowBits[W](used))
}
