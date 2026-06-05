package license

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const LicenseFileName = "license.dat"

const machineIDCacheDuration = 10 * time.Minute

type Store struct {
	Dir            string
	mu             sync.RWMutex
	machineIDCache string
	machineIDTime  time.Time
	hardwareCache  *HardwareSnapshot
}

func NewStore(dir string) *Store {
	return &Store{Dir: dir}
}

func (s *Store) LicensePath() string {
	return filepath.Join(s.Dir, LicenseFileName)
}

func (s *Store) Load() (*LocalLicense, error) {
	data, err := os.ReadFile(s.LicensePath())
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("读取授权文件失败: %w", err)
	}

	if plaintext, err := dpapiDecrypt(data); err == nil {
		data = plaintext
	}

	var lic LocalLicense
	if err := json.Unmarshal(data, &lic); err != nil {
		return nil, fmt.Errorf("解析授权文件失败: %w", err)
	}

	return &lic, nil
}

func (s *Store) Save(lic *LocalLicense) error {
	data, err := json.Marshal(lic)
	if err != nil {
		return ErrSaveFailed
	}

	encrypted, err := dpapiEncrypt(data)
	if err != nil {
		return ErrSaveFailed
	}
	data = encrypted

	os.MkdirAll(s.Dir, 0755)
	if err := os.WriteFile(s.LicensePath(), data, 0644); err != nil {
		return ErrSaveFailed
	}

	return nil
}

func (s *Store) Delete() error {
	if err := os.Remove(s.LicensePath()); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func (s *Store) cachedMachineID() string {
	s.mu.RLock()
	cached := s.machineIDCache
	cachedTime := s.machineIDTime
	s.mu.RUnlock()

	if cached != "" && time.Since(cachedTime) < machineIDCacheDuration {
		return cached
	}

	hw := CollectHardwareInfo()
	id := generateMachineIDFromHW(hw)

	s.mu.Lock()
	s.machineIDCache = id
	s.machineIDTime = time.Now()
	s.hardwareCache = &hw
	s.mu.Unlock()

	return id
}

func (s *Store) cachedHardware() HardwareSnapshot {
	s.cachedMachineID()
	s.mu.RLock()
	hw := s.hardwareCache
	s.mu.RUnlock()
	if hw == nil {
		return HardwareSnapshot{}
	}
	return *hw
}

func (s *Store) Status(lic *LocalLicense) *LicenseStatus {
	currentMachineID := s.cachedMachineID()
	status := &LicenseStatus{
		MachineCode: currentMachineID,
	}

	if lic == nil {
		status.OK = true
		status.Licensed = false
		status.Reason = "LICENSE_REQUIRED"
		return status
	}

	if lic.LastRunAt != "" {
		lastRun, err := time.ParseInLocation("2006-01-02 15:04:05", lic.LastRunAt, time.Local)
		if err == nil {
			if time.Now().Add(-5*time.Minute).Before(lastRun) && time.Now().Before(lastRun) {
				status.OK = true
				status.Licensed = false
				status.Reason = "TIME_ANOMALY"
				return status
			}
		}
	}

	status.Licensed = true
	status.Customer = lic.Customer
	status.Features = lic.Features
	status.LicenseExpiresAt = lic.LicenseExpiresAt
	status.OK = true

	status.MachineMatched = lic.MachineID == "" || strings.EqualFold(lic.MachineID, currentMachineID)

	if !status.MachineMatched {
		currentHW := s.cachedHardware()
		status.MatchScore = ScoreMachineMatch(currentHW, lic.HardwareSnapshot)
		if status.MatchScore == 0 && lic.MachineID != "" {
			status.MatchScore = 7
		}
		status.MaxScore = MaxMatchScore(s.cachedHardware(), lic.HardwareSnapshot)
		status.Licensed = false
		status.Reason = ErrMachineMismatch.Code
		return status
	}

	status.MatchScore = ScoreMachineMatch(s.cachedHardware(), lic.HardwareSnapshot)

	// Determine effective license expiry (earliest of all expiry sources)
	expired := false
	if lic.LicenseExpiresAt != "" {
		expiresAt, ok := parseLicenseTime(lic.LicenseExpiresAt)
		if ok && time.Now().After(expiresAt) {
			expired = true
		}
	}
	if lic.ActivationCodeValidHours > 0 {
		activatedAt, ok := parseLicenseTime(lic.ActivatedAt)
		if ok {
			computedExpiry := activatedAt.Add(time.Duration(lic.ActivationCodeValidHours) * time.Hour)
			if time.Now().After(computedExpiry) {
				expired = true
			}
		}
	}
	if expired {
		status.OK = true
		status.Licensed = false
		status.Reason = "LICENSE_EXPIRED"
	}

	return status
}

func (s *Store) ValidateActivationCode(code *ActivationCode) error {
	return ValidateActivationCodeForMachine(code, s.cachedMachineID())
}

func ValidateActivationCodeForMachine(code *ActivationCode, machineID string) error {
	if code == nil {
		return ErrInvalidFormat
	}

	if code.Payload.Product != "etl-flow" {
		return ErrProductMismatch
	}

	if !VerifySignature(code) {
		return ErrInvalidSignature
	}

	if code.Payload.MachineID != "" && !strings.EqualFold(code.Payload.MachineID, machineID) {
		return ErrMachineMismatch
	}

	now := time.Now()

	if code.Payload.IssuedAt != "" {
		issuedAt, err := time.Parse(time.RFC3339, code.Payload.IssuedAt)
		if err == nil && now.Before(issuedAt) {
			return ErrNotYetValid
		}
	}

	if code.Payload.ExpiresAt != "" {
		expiresAt, err := time.Parse(time.RFC3339, code.Payload.ExpiresAt)
		if err == nil && now.After(expiresAt) {
			return ErrExpired
		}
	}

	hasFlowFeature := false
	for _, f := range code.Payload.Features {
		if f == "flow_graph" {
			hasFlowFeature = true
			break
		}
	}
	if !hasFlowFeature {
		return ErrFeatureNotIncluded
	}

	return nil
}

func (s *Store) Activate(code *ActivationCode) (*LocalLicense, error) {
	existing, _ := s.Load()
	if existing != nil {
		currentMachineID := s.cachedMachineID()
		if existing.MachineID == "" || strings.EqualFold(existing.MachineID, currentMachineID) {
			if s.Status(existing).Licensed {
				return nil, ErrAlreadyActivated
			}
		}
	}

	if err := s.ValidateActivationCode(code); err != nil {
		return nil, err
	}

	machineID := s.cachedMachineID()
	hw := s.cachedHardware()

	activatedAt := time.Now()

	// Compute license expiry: min(LicenseExpiresAt, ActivatedAt + ValidHours)
	licenseExpiresAt := code.Payload.LicenseExpiresAt
	if code.Payload.ValidHours > 0 {
		computedExpiry := activatedAt.Add(time.Duration(code.Payload.ValidHours) * time.Hour)
		if licenseExpiresAt == "" {
			licenseExpiresAt = computedExpiry.Format("2006-01-02 15:04:05")
		} else if parsedLicenseExp, ok := parseLicenseTime(licenseExpiresAt); ok && computedExpiry.Before(parsedLicenseExp) {
			licenseExpiresAt = computedExpiry.Format("2006-01-02 15:04:05")
		}
	}

	lic := &LocalLicense{
		Product:                  code.Payload.Product,
		ActivationID:             code.Payload.ActivationID,
		Customer:                 code.Payload.Customer,
		MachineID:                machineID,
		HardwareSnapshot:         hw,
		Features:                 code.Payload.Features,
		ActivatedAt:              activatedAt.Format("2006-01-02 15:04:05"),
		ActivationCodeIssuedAt:   code.Payload.IssuedAt,
		ActivationCodeExpiresAt:  code.Payload.ExpiresAt,
		ActivationCodeValidHours: code.Payload.ValidHours,
		LicenseExpiresAt:         licenseExpiresAt,
		LastRunAt:                time.Now().Format("2006-01-02 15:04:05"),
		LicenseVersion:           1,
	}

	if err := s.Save(lic); err != nil {
		return nil, err
	}

	return lic, nil
}

func parseLicenseTime(value string) (time.Time, bool) {
	layouts := []string{
		time.RFC3339,
		"2006-01-02 15:04:05",
		"2006-01-02",
	}
	for _, layout := range layouts {
		parsed, err := time.Parse(layout, value)
		if err == nil {
			return parsed, true
		}
	}
	return time.Time{}, false
}

func GenerateMachineID() string {
	return generateMachineIDFromHW(CollectHardwareInfo())
}

func generateMachineIDFromHW(hw HardwareSnapshot) string {
	data := hw.MachineGUIDHash + hw.BIOSUUIDHash + hw.BoardSNHash + hw.DiskSNHash + hw.CPUIDHash + hw.SystemModelHash + hw.GPUHash + hw.TotalMemHash
	for _, mac := range hw.MACHashes {
		data += mac
	}
	for _, ram := range hw.RAMHashes {
		data += ram
	}
	if data == "" {
		if hostname, err := os.Hostname(); err == nil && hostname != "" {
			data = "host:" + hostname
		}
	}
	if data == "" {
		return fmt.Sprintf("M-%d", time.Now().UnixNano())
	}
	h := sha256.Sum256([]byte(data))
	return fmt.Sprintf("%x", h)
}
