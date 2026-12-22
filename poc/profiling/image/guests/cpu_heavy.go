package main

import "fmt"

//go:noinline
func spinHot(x uint32) uint32 {
	for i := range uint32(2000000) {
		x = (x ^ i) * 16777619
		x = x<<5 | x>>27
	}
	return x
}

func main() {
	x := uint32(1)
	for range 60 {
		x = spinHot(x)
	}
	fmt.Println(x)
}
