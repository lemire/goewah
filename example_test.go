package goewah_test

import (
	"bytes"
	"fmt"

	"github.com/lemire/goewah"
)

func Example() {
	a := goewah.New64(1, 2, 3, 1000)
	b := goewah.New64(2, 1000, 5000)

	fmt.Println(a.And(b))
	fmt.Println(a.Or(b))
	fmt.Println(a.Xor(b))
	fmt.Println(a.AndNot(b))
	// Output:
	// {2,1000}
	// {1,2,3,1000,5000}
	// {1,3,5000}
	// {1,3}
}

func ExampleBitmap_All() {
	b := goewah.New64()
	for i := 10; i < 50; i += 10 {
		b.Set(i)
	}
	b.Clear(20)
	for v := range b.All() {
		fmt.Println(v)
	}
	// Output:
	// 10
	// 30
	// 40
}

func ExampleBitmap_Not() {
	b := goewah.New64(0, 2, 4)
	fmt.Println(b.Len(), b.Not())
	b.Extend(8, false)
	fmt.Println(b.Len(), b.Not())
	// Output:
	// 5 {1,3}
	// 8 {1,3,5,6,7}
}

func ExampleBitmap_WriteTo() {
	var file bytes.Buffer
	if _, err := goewah.New32(1, 2, 300).WriteTo(&file); err != nil {
		panic(err)
	}

	var b goewah.Bitmap32
	if _, err := b.ReadFrom(&file); err != nil {
		panic(err)
	}
	fmt.Println(&b)
	// Output: {1,2,300}
}
