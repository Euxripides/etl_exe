package main

import (
	"fmt"

	"etl-flow/internal/license"
)

func main() {
	machineID := license.GenerateMachineID()
	hw := license.CollectHardwareInfo()

	fmt.Printf("机器码: %s\n", machineID)
	fmt.Println()
	fmt.Println("硬件信息:")
	if hw.BIOSUUIDHash != "" {
		fmt.Printf("  BIOS UUID: %s\n", hw.BIOSUUIDHash)
	}
	if hw.BoardSNHash != "" {
		fmt.Printf("  主板序列号: %s\n", hw.BoardSNHash)
	}
	if hw.DiskSNHash != "" {
		fmt.Printf("  硬盘序列号: %s\n", hw.DiskSNHash)
	}
	if hw.CPUIDHash != "" {
		fmt.Printf("  CPU ID: %s\n", hw.CPUIDHash)
	}
	if hw.MachineGUIDHash != "" {
		fmt.Printf("  MachineGUID: %s\n", hw.MachineGUIDHash)
	}
	if len(hw.MACHashes) > 0 {
		fmt.Printf("  MAC 地址数: %d\n", len(hw.MACHashes))
	}
}
