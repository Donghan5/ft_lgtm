// Go checks every index: the program panics and exits with code 2.
package main

import "fmt"

func main() {
	primes := []int{2, 3, 5, 7}
	for index := 0; index <= len(primes); index++ {
		fmt.Printf("prime %d is %d\n", index, primes[index])
	}
}
