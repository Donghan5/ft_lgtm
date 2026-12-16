// Go refuses a program with an unused variable.
package main

import "fmt"

func main() {
	unused := 42
	fmt.Println("never printed")
}
