package goewah

import (
	"math/rand/v2"
	"testing"
)

func BenchmarkOperations(b *testing.B) {
	b.Run("32", benchmarkOperations[uint32])
	b.Run("64", benchmarkOperations[uint64])
}

func benchmarkOperations[W Word](b *testing.B) {
	const words = 50000
	length := words * wordBits[W]()
	r := rand.New(rand.NewPCG(1, 1))
	make := func(gap int) *Bitmap[W] {
		x := new(Bitmap[W])
		for i := r.IntN(gap); i < length; i += 1 + r.IntN(gap) {
			x.Set(i)
		}
		x.Extend(length, false)
		return x
	}
	sparse1, sparse2, dense1, dense2 := make(2000), make(2000), make(4), make(4)
	for _, x := range []struct {
		name string
		f    func()
	}{
		{"sparse-and-sparse", func() { sparse1.And(sparse2) }},
		{"sparse-or-sparse", func() { sparse1.Or(sparse2) }},
		{"sparse-xor-dense", func() { sparse1.Xor(dense1) }},
		{"dense-and-dense", func() { dense1.And(dense2) }},
		{"dense-andnot-sparse", func() { dense1.AndNot(sparse1) }},
		{"dense-not", func() { dense1.Not() }},
		{"sparse-count", func() { sparse1.Count() }},
		{"sparse-iterate", func() {
			for range sparse1.All() {
			}
		}},
		{"dense-iterate", func() {
			for range dense1.All() {
			}
		}},
	} {
		b.Run(x.name, func(b *testing.B) {
			b.ReportAllocs()
			for range b.N {
				x.f()
			}
		})
	}
	b.Run("append", func(b *testing.B) {
		for range b.N {
			x := new(Bitmap[W])
			for i := 0; i < 100000; i++ {
				x.Set(3 * i)
			}
		}
	})
	b.Run("set-descending", func(b *testing.B) {
		for range b.N {
			x := new(Bitmap[W])
			for i := 20000; i >= 0; i-- {
				x.Set(3 * i)
			}
		}
	})
	b.Run("set-random", func(b *testing.B) {
		p := rand.New(rand.NewPCG(1, 1)).Perm(20000)
		for range b.N {
			x := new(Bitmap[W])
			for _, i := range p {
				x.Set(100 * i)
			}
		}
	})
}
