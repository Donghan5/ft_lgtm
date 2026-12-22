package main

import "fmt"

var kept [][]byte

func main() {
	for range 20 {
		kept = append(kept, make([]byte, 100000))
	}
	fmt.Println(len(kept))
}
