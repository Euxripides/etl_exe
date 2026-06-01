package license

import "encoding/json"

type ActivationPayload struct {
	Product          string   `json:"product"`
	ActivationID     string   `json:"activation_id"`
	MachineID        string   `json:"machine_id,omitempty"`
	Customer         string   `json:"customer"`
	IssuedAt         string   `json:"issued_at"`
	ExpiresAt        string   `json:"expires_at"`
	ValidHours       int      `json:"valid_hours"`
	Features         []string `json:"features"`
	LicenseExpiresAt string   `json:"license_expires_at"`
	Nonce            string   `json:"nonce"`
}

type ActivationCode struct {
	Payload   ActivationPayload `json:"payload"`
	Signature string            `json:"signature"`
}

type HardwareSnapshot struct {
	BIOSUUIDHash    string   `json:"bios_uuid_hash"`
	BoardSNHash     string   `json:"board_sn_hash"`
	DiskSNHash      string   `json:"disk_sn_hash"`
	CPUIDHash       string   `json:"cpu_id_hash"`
	MachineGUIDHash string   `json:"machine_guid_hash"`
	MACHashes       []string `json:"mac_hashes"`
	RAMHashes       []string `json:"ram_hashes"`
	SystemModelHash string   `json:"system_model_hash"`
	GPUHash         string   `json:"gpu_hash"`
	TotalMemHash    string   `json:"total_mem_hash"`
}

type LocalLicense struct {
	Product                  string           `json:"product"`
	ActivationID             string           `json:"activation_id"`
	Customer                 string           `json:"customer"`
	MachineID                string           `json:"machine_id"`
	HardwareSnapshot         HardwareSnapshot `json:"hardware_snapshot"`
	Features                 []string         `json:"features"`
	ActivatedAt              string           `json:"activated_at"`
	ActivationCodeIssuedAt   string           `json:"activation_code_issued_at"`
	ActivationCodeExpiresAt  string           `json:"activation_code_expires_at"`
	ActivationCodeValidHours int              `json:"activation_code_valid_hours"`
	LicenseExpiresAt         string           `json:"license_expires_at"`
	LastRunAt                string           `json:"last_run_at"`
	LicenseVersion           int              `json:"license_version"`
}

type LicenseStatus struct {
	OK               bool     `json:"ok"`
	Licensed         bool     `json:"licensed"`
	Customer         string   `json:"customer,omitempty"`
	MachineMatched   bool     `json:"machineMatched,omitempty"`
	MatchScore       int      `json:"matchScore"`
	MaxScore         int      `json:"maxScore"`
	Features         []string `json:"features,omitempty"`
	LicenseExpiresAt string   `json:"licenseExpiresAt,omitempty"`
	MachineCode      string   `json:"machineCode,omitempty"`
	Reason           string   `json:"reason,omitempty"`
}

type ActivationRequest struct {
	ActivationCode string `json:"activation_code"`
}

type ActivateResponse struct {
	OK      bool   `json:"ok"`
	Message string `json:"message"`
}

type LicenseError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Detail  string `json:"detail,omitempty"`
}

func (e *LicenseError) Error() string {
	b, _ := json.Marshal(e)
	return string(b)
}
