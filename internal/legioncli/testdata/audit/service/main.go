package main

import (
	"fmt"

	"example.test/service/internal/store"
)

func main() {
	value := compute(41)
	fmt.Println(store.Save(value))
}

func compute(input int) int {
	return input + 1
}
