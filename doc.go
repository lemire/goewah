// Package goewah provides compressed bitmaps, also known as bitsets, in the EWAH
// format. It can read and write the files of JavaEWAH and the EWAH bitmaps of Git.
//
// A bitmap is a set of nonnegative integers:
//
//	a := goewah.New64(1, 2, 3, 1000)
//	b := goewah.New64(2, 1000, 5000)
//	fmt.Println(a.And(b)) // {2,1000}
//	for v := range a.Or(b).All() {
//		fmt.Println(v)
//	}
//
// The format uses either 64-bit words ([Bitmap64]) or 32-bit words ([Bitmap32]).
// Both have the same methods. Prefer 64-bit words unless you need the 32-bit
// format: they are usually faster, whereas 32-bit words may use less memory.
//
// Bitmaps are fast to combine and to iterate over, and adding values in
// increasing order is fast. Changing or checking a value inside the bitmap
// requires a search through the compressed words.
//
// Bitmaps are always stored in the canonical form described at
// https://github.com/lemire/ewah_format: for a given length, a set of values has
// exactly one representation.
package goewah
