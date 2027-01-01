package goewah

type operation int

const (
	and operation = iota
	or
	xor
	andNot
)

// And returns the intersection of two bitmaps.
//
// The length of the result of And, Or, Xor and AndNot is that of the longest
// bitmap.
func (b *Bitmap[W]) And(other *Bitmap[W]) *Bitmap[W] { return merge(b, other, and) }

// Or returns the union of two bitmaps.
func (b *Bitmap[W]) Or(other *Bitmap[W]) *Bitmap[W] { return merge(b, other, or) }

// Xor returns the values that are in exactly one of two bitmaps.
func (b *Bitmap[W]) Xor(other *Bitmap[W]) *Bitmap[W] { return merge(b, other, xor) }

// AndNot returns the values of b that are not in the other bitmap.
func (b *Bitmap[W]) AndNot(other *Bitmap[W]) *Bitmap[W] { return merge(b, other, andNot) }

// Not returns the values smaller than Len that are not in the bitmap.
func (b *Bitmap[W]) Not() *Bitmap[W] {
	r := b.Clone()
	for pos := 0; pos < len(r.buf); {
		bit, run, lits := decode(r.buf[pos])
		r.buf[pos] = encode[W](!bit && run > 0, run, lits)
		literals := r.buf[pos+1 : pos+1+lits]
		for i := range literals {
			literals[i] = ^literals[i]
		}
		pos += 1 + lits
	}
	r.finish(r.size)
	return r
}

// Intersects reports whether two bitmaps have a value in common. It stops at the
// first one.
func (b *Bitmap[W]) Intersects(other *Bitmap[W]) bool {
	x, y := cursor[W]{buf: b.buf}, cursor[W]{buf: other.buf}
	for x.load() && y.load() {
		n := overlap(&x, &y)
		switch {
		case x.run > 0 && y.run > 0:
			if x.bit && y.bit {
				return true
			}
		case x.run > 0:
			if x.bit && anySet(y.literals[:n]) {
				return true
			}
		case y.run > 0:
			if y.bit && anySet(x.literals[:n]) {
				return true
			}
		default:
			for i, w := range x.literals[:n] {
				if w&y.literals[i] != 0 {
					return true
				}
			}
		}
		x.skip(n)
		y.skip(n)
	}
	return false
}

func anySet[W Word](words []W) bool {
	for _, w := range words {
		if w != 0 {
			return true
		}
	}
	return false
}

func (op operation) bit(x, y bool) bool {
	switch op {
	case and:
		return x && y
	case or:
		return x || y
	case xor:
		return x != y
	default:
		return x && !y
	}
}

func merge[W Word](a, b *Bitmap[W], op operation) *Bitmap[W] {
	r := &Bitmap[W]{buf: make([]W, 1, 1+max(len(a.buf), len(b.buf)))}
	size := max(a.size, b.size)
	x, y := cursor[W]{buf: a.buf}, cursor[W]{buf: b.buf}
	for {
		// A bitmap that has no more words is followed by zeros.
		moreX, moreY := x.load(), y.load()
		if !moreX && !moreY {
			break
		} else if !moreX {
			x.bit, x.run = false, y.run+uint64(len(y.literals))
		} else if !moreY {
			y.bit, y.run = false, x.run+uint64(len(x.literals))
		}
		n := overlap(&x, &y)
		switch {
		case x.run > 0 && y.run > 0:
			r.addRun(op.bit(x.bit, y.bit), n)
		case x.run > 0:
			r.addBlock(&y, int(n), op.bit(x.bit, false), op.bit(x.bit, true))
		case y.run > 0:
			r.addBlock(&x, int(n), op.bit(false, y.bit), op.bit(true, y.bit))
		default:
			r.addMerged(x.literals[:n], y.literals[:n], op)
		}
		x.skip(n)
		y.skip(n)
	}
	r.finish(size)
	return r
}

// addBlock appends the next n literals of a bitmap after replacing each 0 bit
// with zero and each 1 bit with one.
func (b *Bitmap[W]) addBlock(c *cursor[W], n int, zero, one bool) {
	if zero == one {
		b.addRun(zero, uint64(n))
		return
	}
	flip := fill[W](zero)
	// The bitmap is packed: only its very last literal can be 0 or ~0.
	if c.next == len(c.buf) && n == len(c.literals) {
		b.addFlipped(c.literals[:n-1], flip)
		b.addWord(c.literals[n-1] ^ flip)
	} else {
		b.addFlipped(c.literals[:n], flip)
	}
}

// addMerged appends the result of an operation between literals.
func (b *Bitmap[W]) addMerged(x, y []W, op operation) {
	y = y[:len(x)]
	switch op {
	case and:
		for i, w := range x {
			b.addWord(w & y[i])
		}
	case or:
		for i, w := range x {
			b.addWord(w | y[i])
		}
	case xor:
		for i, w := range x {
			b.addWord(w ^ y[i])
		}
	default:
		for i, w := range x {
			b.addWord(w &^ y[i])
		}
	}
}

// cursor reads the words of a bitmap: those of a run, then literals.
type cursor[W Word] struct {
	buf      []W
	next     int // position of the next marker
	bit      bool
	run      uint64
	literals []W
}

// load reads the next marker if all words were skipped. It reports whether
// there are words left.
func (c *cursor[W]) load() bool {
	for c.run == 0 && len(c.literals) == 0 {
		if c.next == len(c.buf) {
			return false
		}
		var lits int
		c.bit, c.run, lits = decode(c.buf[c.next])
		c.literals = c.buf[c.next+1 : c.next+1+lits]
		c.next += 1 + lits
	}
	return true
}

// skip moves forward by n words, all from the run or all literals.
func (c *cursor[W]) skip(n uint64) {
	if c.run > 0 {
		c.run -= n
	} else {
		c.literals = c.literals[n:]
	}
}

// overlap returns how many words can be processed at once.
func overlap[W Word](x, y *cursor[W]) uint64 {
	return min(x.available(), y.available())
}

func (c *cursor[W]) available() uint64 {
	if c.run > 0 {
		return c.run
	}
	return uint64(len(c.literals))
}
