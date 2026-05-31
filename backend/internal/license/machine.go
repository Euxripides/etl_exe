package license

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strings"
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
	return exec.CommandContext(ctx, name, arg...).Output()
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

func GetMachineCode() string {
	return GenerateMachineID()
}
