# goewah

[![Go Reference](https://pkg.go.dev/badge/github.com/lemire/goewah.svg)](https://pkg.go.dev/github.com/lemire/goewah)
[![CI](https://github.com/lemire/goewah/actions/workflows/ci.yml/badge.svg)](https://github.com/lemire/goewah/actions/workflows/ci.yml)

Compressed bitmaps (bitsets) in Go, in the [EWAH format](https://github.com/lemire/ewah_format).

- 64-bit and 32-bit formats, with the same API
- Reads and writes the files of [JavaEWAH](https://github.com/lemire/javaewah), and the EWAH
  bitmaps of Git
- No dependencies, no `unsafe`

## Install

You need Go 1.23 or better.

    go get github.com/lemire/goewah

## Usage

```go
package main

import (
	"fmt"

	"github.com/lemire/goewah"
)

func main() {
	a := goewah.New64(1, 2, 3, 1000)
	b := goewah.New64(2, 1000)
	b.Set(5000)

	fmt.Println(a.And(b))    // {2,1000}
	fmt.Println(a.Or(b))     // {1,2,3,1000,5000}
	fmt.Println(a.Xor(b))    // {1,3,5000}
	fmt.Println(a.AndNot(b)) // {1,3}

	for v := range a.All() {
		fmt.Println(v)
	}
}
```

| | |
|---|---|
| Create | `New64`, `New32`, or the zero value of `Bitmap64` and `Bitmap32` |
| Modify | `Set`, `Clear`, `Extend` |
| Query | `Contains`, `Count`, `IsEmpty`, `All`, `Equal`, `Intersects`, `Len`, `SizeInBytes` |
| Combine (returns a new bitmap) | `And`, `Or`, `Xor`, `AndNot`, `Not`, `Clone` |
| Store | `WriteTo`, `ReadFrom`, `MarshalBinary`, `UnmarshalBinary`, `AppendBinary` |

See the [documentation](https://pkg.go.dev/github.com/lemire/goewah).

### Good to know

- **Add values in increasing order** if you can: it takes constant time per value. `Contains`,
  `Clear`, and `Set` on smaller values search through the compressed words.
- **A bitmap has a length in bits**, which is one more than the largest value that was ever set,
  unless you call `Extend`. It matters for `Not`, which goes up to that length.
- **Use the same word size** for the bitmaps that you combine, and to read a file: it does not say
  which one it uses. Prefer 64-bit words unless you need the 32-bit format.

## When to use EWAH

EWAH works well when bits come in long runs of zeros or ones, and when you mostly combine bitmaps
and iterate over them. If you need fast random access,
[Roaring bitmaps](https://github.com/RoaringBitmap/roaring) are often a better choice. If your sets are small or
dense, try a [plain bitset](https://github.com/bits-and-blooms/bitset).

## Canonical form

For a given length, a set of values always has the same representation, whatever the operations
that led to it. The [specification](https://github.com/lemire/ewah_format) has the details, and its
test vectors are part of the tests of this library. Bitmaps written by older libraries may not
be in that form: they are converted when you read them.

## Other implementations

EWAH is also available in other languages:

- C++: [EWAHBoolArray](https://github.com/lemire/EWAHBoolArray)
- C: [cewah](https://github.com/lemire/cewah)
- Java: [JavaEWAH](https://github.com/lemire/javaewah)
- C#: [CSharpEWAH](https://github.com/lemire/csharpewah)
- Rust: [rsewah](https://github.com/lemire/rsewah)
- Python: [pyewah](https://github.com/lemire/pyewah)

The format is specified at [ewah_format](https://github.com/lemire/ewah_format), with test vectors.

## Testing

    go test ./...
    go test -run xxx -bench .
    go test -run xxx -fuzz FuzzUnmarshal -fuzztime 1m

## License

Apache License 2.0
