package goewah

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
)

// ErrInvalid is returned, possibly wrapped, when reading data that is not a
// valid bitmap.
var ErrInvalid = errors.New("goewah: invalid bitmap")

// The format is that of JavaEWAH, in big-endian order: the length in bits, the
// number of words, the words, and the position of the last marker. All are
// 32-bit integers, except for the words in the 64-bit format.

// AppendBinary appends the serialized bitmap to data. It fails if the bitmap has
// more than 2^31-1 bits.
func (b *Bitmap[W]) AppendBinary(data []byte) ([]byte, error) {
	if b.size > math.MaxInt32 {
		return data, fmt.Errorf("goewah: cannot serialize a bitmap of %d bits", b.size)
	}
	words := b.buf
	if len(words) == 0 {
		words = []W{0}
	}
	data = binary.BigEndian.AppendUint32(data, uint32(b.size))
	data = binary.BigEndian.AppendUint32(data, uint32(len(words)))
	for _, w := range words {
		if wordBits[W]() == 64 {
			data = binary.BigEndian.AppendUint64(data, uint64(w))
		} else {
			data = binary.BigEndian.AppendUint32(data, uint32(w))
		}
	}
	return binary.BigEndian.AppendUint32(data, uint32(b.last)), nil
}

// MarshalBinary implements [encoding.BinaryMarshaler]. See AppendBinary.
func (b *Bitmap[W]) MarshalBinary() ([]byte, error) { return b.AppendBinary(nil) }

// UnmarshalBinary implements [encoding.BinaryUnmarshaler]. The data must contain
// one bitmap and nothing else.
func (b *Bitmap[W]) UnmarshalBinary(data []byte) error {
	r := bytes.NewReader(data)
	var result Bitmap[W]
	if _, err := result.ReadFrom(r); err != nil {
		return err
	}
	if r.Len() > 0 {
		return fmt.Errorf("%w: %d bytes after the bitmap", ErrInvalid, r.Len())
	}
	*b = result
	return nil
}

// WriteTo implements [io.WriterTo]. See AppendBinary.
func (b *Bitmap[W]) WriteTo(w io.Writer) (int64, error) {
	data, err := b.MarshalBinary()
	if err != nil {
		return 0, err
	}
	n, err := w.Write(data)
	return int64(n), err
}

// ReadFrom replaces the bitmap with one read from r. Unlike other ReadFrom
// methods, it stops at the end of the bitmap, so that several bitmaps can be
// read from the same reader. It is safe to read untrusted data. If there is an
// error, the bitmap does not change.
func (b *Bitmap[W]) ReadFrom(r io.Reader) (int64, error) {
	var header [8]byte
	n, err := io.ReadFull(r, header[:])
	read := int64(n)
	if err != nil {
		return read, err
	}
	size := binary.BigEndian.Uint32(header[:4])
	count := int64(binary.BigEndian.Uint32(header[4:]))
	if size > math.MaxInt32 {
		return read, fmt.Errorf("%w: too many bits", ErrInvalid)
	}

	// Do not trust the count: only allocate memory for the data that we get.
	var words []W
	var chunk [4096]byte
	wordBytes := int64(wordBits[W]() / 8)
	for left := count * wordBytes; left > 0; {
		n, err := io.ReadFull(r, chunk[:min(left, int64(len(chunk)))])
		read += int64(n)
		if err != nil {
			return read, unexpected(err)
		}
		left -= int64(n)
		for p := chunk[:n]; len(p) > 0; p = p[wordBytes:] {
			if wordBytes == 8 {
				words = append(words, W(binary.BigEndian.Uint64(p)))
			} else {
				words = append(words, W(binary.BigEndian.Uint32(p)))
			}
		}
	}
	n, err = io.ReadFull(r, header[:4])
	read += int64(n)
	if err != nil {
		return read, unexpected(err)
	}
	result, err := fromWords(int(size), words, int(binary.BigEndian.Uint32(header[:4])))
	if err != nil {
		return read, err
	}
	*b = *result
	return read, nil
}

func unexpected(err error) error {
	if err == io.EOF {
		return io.ErrUnexpectedEOF
	}
	return err
}

// fromWords checks a sequence of markers and literals, which may not be packed,
// and returns a packed bitmap.
func fromWords[W Word](size int, words []W, last int) (*Bitmap[W], error) {
	b := &Bitmap[W]{buf: make([]W, 1, len(words)+1), size: size}
	expected := uint64(b.words())
	total, previous := uint64(0), 0
	for pos := 0; pos < len(words); {
		bit, run, lits := decode(words[pos])
		if lits >= len(words)-pos {
			return nil, fmt.Errorf("%w: missing literal words", ErrInvalid)
		}
		total += run + uint64(lits)
		if total > expected {
			break
		}
		b.addRun(bit, run)
		for _, w := range words[pos+1 : pos+1+lits] {
			b.addWord(w)
		}
		previous = pos
		pos += 1 + lits
	}
	if total != expected {
		return nil, fmt.Errorf("%w: the number of words does not match the length", ErrInvalid)
	}
	if last != previous {
		return nil, fmt.Errorf("%w: wrong position for the last marker", ErrInvalid)
	}
	b.finish(size)
	return b, nil
}
