package license

import (
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strings"
)

func CollectHardwareInfo() HardwareSnapshot {
	hw := HardwareSnapshot{
		BIOSUUIDHash:    hashField(getBIOSUUID()),
		BoardSNHash:     hashField(getBoardSerial()),
		DiskSNHash:      hashField(getDiskSerial()),
		CPUIDHash:       hashField(getCPUID()),
		MachineGUIDHash: hashField(getMachineGUID()),
		MACHashes:       getMACHashes(),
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

func getBIOSUUID() string {
	out, err := exec.Command("wmic", "csproduct", "get", "uuid").Output()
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
	out, err := exec.Command("wmic", "baseboard", "get", "serialnumber").Output()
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
	out, err := exec.Command("wmic", "diskdrive", "get", "serialnumber").Output()
	if err != nil {
		return ""
	}
	lines := strings.Split(string(out), "\n")
	if len(lines) >= 2 {
		return strings.TrimSpace(lines[1])
	}
	return ""
}

func getCPUID() string {
	out, err := exec.Command("wmic", "cpu", "get", "processorid").Output()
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
		out, err := exec.Command("reg", "query", "HKLM\\SOFTWARE\\Microsoft\\Cryptography", "/v", "MachineGuid").Output()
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
	out, err := exec.Command("getmac", "/FO", "CSV", "/NH").Output()
	if err != nil {
		return nil
	}

	var macs []string
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.Split(line, ",")
		if len(parts) >= 1 {
			mac := strings.Trim(parts[0], "\"")
			mac = strings.ToUpper(strings.ReplaceAll(mac, "-", ""))
			if mac != "" && len(mac) == 12 {
				macs = append(macs, mac)
			}
		}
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

func GetMachineCode() string {
	return GenerateMachineID()
}
