package goewah

import (
	"bytes"
	"errors"
	"io"
	"math/rand/v2"
	"os"
	"slices"
	"testing"
)

func TestReadJava(t *testing.T) { run32and64(t, testReadJava[uint32], testReadJava[uint64]) }

func testReadJava[W Word](t *testing.T) {
	name := map[int]string{32: "testdata/java32.bin", 64: "testdata/java64.bin"}[wordBits[W]()]
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	var b, want Bitmap[W]
	if err := b.UnmarshalBinary(data); err != nil {
		t.Fatal(err)
	}
	for _, v := range []int{1, 2, 3, 1000, 1001, 5000} {
		want.Set(v)
	}
	want.Extend(6000, true)
	want.Extend(7001, false)
	if b.Len() != 7001 || !b.Equal(&want) {
		t.Errorf("got %v", &b)
	}
	if got, _ := want.MarshalBinary(); !bytes.Equal(got, data) {
		t.Errorf("wrote %x, expected %x", got, data)
	}
}

func TestStream(t *testing.T) { run32and64(t, testStream[uint32], testStream[uint64]) }

func testStream[W Word](t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	var bitmaps []*Bitmap[W]
	var stream bytes.Buffer
	for range 200 {
		b, _ := random[W](r)
		bitmaps = append(bitmaps, b)
		if _, err := b.WriteTo(&stream); err != nil {
			t.Fatal(err)
		}
	}
	for _, want := range bitmaps {
		var b Bitmap[W]
		size := stream.Len()
		n, err := b.ReadFrom(&stream)
		if err != nil || int(n) != size-stream.Len() {
			t.Fatal(n, err)
		}
		if b.Len() != want.Len() || !b.Equal(want) {
			t.Fatalf("got %v, expected %v", &b, want)
		}
	}
	if _, err := new(Bitmap[W]).ReadFrom(&stream); err != io.EOF {
		t.Errorf("expected EOF, got %v", err)
	}
}

func TestReadNotPacked(t *testing.T) {
	// {3} with 200 bits, without any compression, and with an unused bit set
	words := []uint64{1 << 33, 8, 0, 3 << 33, 0, 0, 1 << 8}
	b, err := fromWords(200, words, 3)
	if err != nil {
		t.Fatal(err)
	}
	bits := make([]bool, 200)
	bits[3] = true
	check(t, b, bits)
}

func TestReadInvalid(t *testing.T) {
	good, _ := New64(3, 700, 701).MarshalBinary()
	for n := range good {
		if err := new(Bitmap64).UnmarshalBinary(good[:n]); err == nil {
			t.Errorf("no error with %d bytes out of %d", n, len(good))
		}
	}
	change := func(pos int, v byte) []byte {
		data := slices.Clone(good)
		data[pos] = v
		return data
	}
	for name, data := range map[string][]byte{
		"extra byte":          append(slices.Clone(good), 0),
		"negative length":     change(0, 0xff),
		"wrong length":        change(2, 0),
		"too many literals":   change(8, 0x70),
		"wrong last position": change(len(good)-1, 1),
	} {
		b := New64(42)
		if err := b.UnmarshalBinary(data); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: got %v", name, err)
		}
		if !b.Equal(New64(42)) {
			t.Errorf("%s: the bitmap changed", name)
		}
	}
}

func FuzzUnmarshal(f *testing.F) {
	for _, b := range []*Bitmap64{New64(), New64(1, 2, 300), New64(3, 700).Not()} {
		data, _ := b.MarshalBinary()
		f.Add(data)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		fuzzUnmarshal[uint32](t, data)
		fuzzUnmarshal[uint64](t, data)
	})
}

func fuzzUnmarshal[W Word](t *testing.T, data []byte) {
	var b Bitmap[W]
	if b.UnmarshalBinary(data) != nil {
		return
	}
	if b.Len() < 1<<16 {
		bits := make([]bool, b.Len())
		for v := range b.All() {
			bits[v] = true
		}
		check(t, &b, bits)
	}
	again, err := b.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	var c Bitmap[W]
	if err := c.UnmarshalBinary(again); err != nil || !c.Equal(&b) {
		t.Fatal("cannot read what we wrote", err)
	}
}
