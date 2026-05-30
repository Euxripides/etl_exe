package main

import (
    "fmt"
    "os"
    "unicode/utf8"
)

func main() {
    data, _ := os.ReadFile("..\\testdata\\real_bank_subset.csv")
    fmt.Printf("File size: %d\n", len(data))
    fmt.Printf("utf8.Valid: %v\n", utf8.Valid(data))
    fmt.Printf("First 50 bytes: % x\n", data[:50])
}
