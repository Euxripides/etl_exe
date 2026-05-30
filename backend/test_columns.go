package main

import (
    "fmt"
    "os"
    "etl-flow/internal/flow"
)

func main() {
    rows, errs, err := flow.ReadFile("..\\testdata\\real_bank_subset.csv")
    if err != nil {
        fmt.Printf("Error: %v\n", err)
        os.Exit(1)
    }
    if len(errs) > 0 {
        fmt.Printf("Parse errors: %v\n", errs)
    }
    if len(rows) == 0 {
        fmt.Println("No rows")
        os.Exit(0)
    }
    fmt.Printf("Total rows: %d\n", len(rows))
    fmt.Println("Headers:")
    for col := range rows[0] {
        fmt.Printf("  '%s'\n", col)
    }
    fmt.Println("\nFirst row values:")
    for col, val := range rows[0] {
        if len(val) > 50 {
            val = val[:50] + "..."
        }
        fmt.Printf("  '%s' = '%s'\n", col, val)
    }
}
