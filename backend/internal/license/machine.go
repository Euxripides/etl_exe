package license

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strings"
	"syscall"
	"time"
)

var (
	cmdTimeout = 10 * time.Second
)

func CollectHardwareInfo() HardwareSnapshot {
	hw := HardwareSnapshot{
		BIOSUUIDHash:    hashField(getBIOSUUID()),
		BoardSNHash:     hashField(getBoardSerial()),
		DiskSNHash:      hashField(getDiskSerial()),
		CPUIDHash:       hashField(getCPUID()),
		MachineGUIDHash: hashField(getMachineGUID()),
		MACHashes:       getMACHashes(),
		RAMHashes:       getRAMHashes(),
		SystemModelHash: hashField(getSystemModel()),
		GPUHash:         hashField(getGPUID()),
		TotalMemHash:    hashField(getTotalMemory()),
	}
	return hw
}

func hashField(s string) string {
	if s == "" {
		return ""
	}
	h := sha256.Sum256([]byte(s))
	return fmt.Sprintf("%x", h)
}

func execWithTimeout(name string, arg ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), cmdTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, arg...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd.Output()
}

func getBIOSUUID() string {
	out, err := execWithTimeout("wmic", "csproduct", "get", "uuid")
	if err != nil {
		return ""
	}
	lines := strings.Split(string(out), "\n")
	if len(lines) >= 2 {
		return strings.TrimSpace(lines[1])
	}
	return ""
}

func getBoardSerial() string {
	out, err := execWithTimeout("wmic", "baseboard", "get", "serialnumber")
	if err != nil {
		return ""
	}
	lines := strings.Split(string(out), "\n")
	if len(lines) >= 2 {
		return strings.TrimSpace(lines[1])
	}
	return ""
}

func getDiskSerial() string {
	out, err := execWithTimeout("wmic", "diskdrive", "get", "serialnumber")
	if err != nil {
		return ""
	}
	var serials []string
	for _, line := range strings.Split(string(out), "\n") {
		s := strings.TrimSpace(line)
		if s != "" && !strings.EqualFold(s, "SerialNumber") {
			serials = append(serials, s)
		}
	}
	sort.Strings(serials)
	return strings.Join(serials, ",")
}

func getCPUID() string {
	out, err := execWithTimeout("wmic", "cpu", "get", "processorid")
	if err != nil {
		return ""
	}
	lines := strings.Split(string(out), "\n")
	if len(lines) >= 2 {
		return strings.TrimSpace(lines[1])
	}
	return ""
}

func getMachineGUID() string {
	data, err := os.ReadFile(`C:\Windows\System32\config\system-profile\AppData\Local\Microsoft\Windows\SystemProfile\SystemProfile.xml`)
	if err != nil {
		out, err := execWithTimeout("reg", "query", "HKLM\\SOFTWARE\\Microsoft\\Cryptography", "/v", "MachineGuid")
		if err != nil {
			return ""
		}
		for _, line := range strings.Split(string(out), "\n") {
			if strings.Contains(line, "MachineGuid") {
				parts := strings.Split(line, "REG_SZ")
				if len(parts) >= 2 {
					return strings.TrimSpace(parts[1])
				}
			}
		}
		return ""
	}
	return string(data)
}

func getMACAddresses() []string {
	out, err := execWithTimeout("getmac", "/FO", "CSV", "/NH", "/V")
	if err != nil {
		return nil
	}

	virtualKeywords := []string{
		"TAP", "VPN", "TUNNEL", "WINTUN", "VIRTUAL",
		"HYPER-V", "VMWARE", "VBOX", "LOOPBACK", "BLUETOOTH",
	}

	var macs []string
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.Split(line, ",")
		if len(parts) < 3 {
			continue
		}
		connName := strings.ToUpper(strings.Trim(parts[0], "\""))
		mac := strings.Trim(parts[2], "\"")
		mac = strings.ToUpper(strings.ReplaceAll(mac, "-", ""))
		if mac == "" || len(mac) != 12 {
			continue
		}
		skip := false
		for _, kw := range virtualKeywords {
			if strings.Contains(connName, kw) {
				skip = true
				break
			}
		}
		if skip {
			continue
		}
		macs = append(macs, mac)
	}
	return macs
}

func getMACHashes() []string {
	macs := getMACAddresses()
	sort.Strings(macs)
	var hashes []string
	for _, mac := range macs {
		h := sha256.Sum256([]byte(mac))
		hashes = append(hashes, fmt.Sprintf("%x", h))
	}
	return hashes
}

func getRAMSerials() []string {
	out, err := execWithTimeout("wmic", "memorychip", "get", "serialnumber")
	if err != nil {
		return nil
	}
	var serials []string
	for _, line := range strings.Split(string(out), "\n") {
		s := strings.TrimSpace(line)
		if s != "" && !strings.EqualFold(s, "SerialNumber") {
			serials = append(serials, s)
		}
	}
	sort.Strings(serials)
	return serials
}

func getRAMHashes() []string {
	serials := getRAMSerials()
	var hashes []string
	for _, s := range serials {
		h := sha256.Sum256([]byte(s))
		hashes = append(hashes, fmt.Sprintf("%x", h))
	}
	return hashes
}

func getSystemModel() string {
	out, err := execWithTimeout("wmic", "computersystem", "get", "manufacturer,model")
	if err != nil {
		return ""
	}
	lines := strings.Split(string(out), "\n")
	if len(lines) >= 2 {
		return strings.TrimSpace(lines[1])
	}
	return ""
}

func getGPUID() string {
	out, err := execWithTimeout("wmic", "path", "win32_videocontroller", "get", "pnpdeviceid")
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(out), "\n") {
		s := strings.TrimSpace(line)
		if s != "" && !strings.EqualFold(s, "PNPDeviceID") {
			return s
		}
	}
	return ""
}

func getTotalMemory() string {
	out, err := execWithTimeout("wmic", "computersystem", "get", "totalphysicalmemory")
	if err != nil {
		return ""
	}
	lines := strings.Split(string(out), "\n")
	if len(lines) >= 2 {
		raw := strings.TrimSpace(lines[1])
		if raw != "" {
			var bytes int64
			fmt.Sscanf(raw, "%d", &bytes)
			gb := bytes / (1024 * 1024 * 1024)
			return fmt.Sprintf("%dGB", gb)
		}
	}
	return ""
}

func GetMachineCode() string {
	return GenerateMachineID()
}

func MaxMatchScore(current, stored HardwareSnapshot) int {
	score := 0
	if stored.MachineGUIDHash != "" {
		score += 3
	}
	if stored.BIOSUUIDHash != "" {
		score += 2
	}
	if stored.BoardSNHash != "" {
		score += 2
	}
	if stored.DiskSNHash != "" {
		score += 2
	}
	if stored.CPUIDHash != "" {
		score += 2
	}
	if stored.SystemModelHash != "" {
		score += 2
	}
	if stored.GPUHash != "" {
		score += 1
	}
	if stored.TotalMemHash != "" {
		score += 1
	}
	if len(stored.MACHashes) > 0 {
		score += 3
	}
	if len(stored.RAMHashes) > 0 {
		score += 2
	}
	return score
}

func ScoreMachineMatch(current, stored HardwareSnapshot) int {
	score := 0
	machineGUIDWeight := 3
	biosWeight := 2
	boardWeight := 2
	diskWeight := 2
	cpuWeight := 2
	macWeight := 3
	ramWeight := 2
	sysModelWeight := 2
	gpuWeight := 1
	memWeight := 1

	if current.MachineGUIDHash != "" && current.MachineGUIDHash == stored.MachineGUIDHash {
		score += machineGUIDWeight
	}
	if current.BIOSUUIDHash != "" && current.BIOSUUIDHash == stored.BIOSUUIDHash {
		score += biosWeight
	}
	if current.BoardSNHash != "" && current.BoardSNHash == stored.BoardSNHash {
		score += boardWeight
	}
	if current.DiskSNHash != "" && current.DiskSNHash == stored.DiskSNHash {
		score += diskWeight
	}
	if current.CPUIDHash != "" && current.CPUIDHash == stored.CPUIDHash {
		score += cpuWeight
	}
	if current.SystemModelHash != "" && current.SystemModelHash == stored.SystemModelHash {
		score += sysModelWeight
	}
	if current.GPUHash != "" && current.GPUHash == stored.GPUHash {
		score += gpuWeight
	}
	if current.TotalMemHash != "" && current.TotalMemHash == stored.TotalMemHash {
		score += memWeight
	}

	if len(current.MACHashes) > 0 || len(stored.MACHashes) > 0 {
		storedSet := make(map[string]bool, len(stored.MACHashes))
		for _, m := range stored.MACHashes {
			storedSet[m] = true
		}
		overlap := 0
		for _, m := range current.MACHashes {
			if storedSet[m] {
				overlap++
			}
		}
		maxLen := len(current.MACHashes)
		if len(stored.MACHashes) > maxLen {
			maxLen = len(stored.MACHashes)
		}
		if maxLen > 0 {
			score += int(float64(macWeight) * float64(overlap) / float64(maxLen))
		}
	}

	if len(current.RAMHashes) > 0 || len(stored.RAMHashes) > 0 {
		storedSet := make(map[string]bool, len(stored.RAMHashes))
		for _, r := range stored.RAMHashes {
			storedSet[r] = true
		}
		overlap := 0
		for _, r := range current.RAMHashes {
			if storedSet[r] {
				overlap++
			}
		}
		maxLen := len(current.RAMHashes)
		if len(stored.RAMHashes) > maxLen {
			maxLen = len(stored.RAMHashes)
		}
		if maxLen > 0 {
			score += int(float64(ramWeight) * float64(overlap) / float64(maxLen))
		}
	}

	return score
}
