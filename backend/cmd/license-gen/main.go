package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"etl-flow/internal/license"
)

func main() {
	mode := flag.String("mode", "activation", "mode: activation, genkey, validate")
	customer := flag.String("customer", "Test User", "customer name")
	activationID := flag.String("activation-id", "", "activation id")
	machineID := flag.String("machine", "", "target machine code")
	validHours := flag.Int("valid-hours", 24, "activation code validity window in hours")
	hoursAlias := flag.Int("hours", 0, "alias for -valid-hours")
	licenseExpires := flag.String("license-expires", "2099-12-31T23:59:59+08:00", "license expiration time")
	out := flag.String("out", "activation.act", "output activation file path")
	codeFile := flag.String("code", "", "activation file path for validate mode")
	keyFile := flag.String("key", "", "private key file path")
	allowAnyMachine := flag.Bool("allow-any-machine", false, "generate a legacy activation that is not bound to a machine")
	force := flag.Bool("force", false, "overwrite key files in genkey mode")
	flag.Parse()

	if *hoursAlias > 0 {
		*validHours = *hoursAlias
	}

	switch *mode {
	case "genkey":
		generateKey(*keyFile, *force)
	case "activation":
		generateActivation(*customer, *activationID, strings.TrimSpace(*machineID), *validHours, *licenseExpires, *out, *keyFile, *allowAnyMachine)
	case "validate":
		if *codeFile != "" {
			*out = *codeFile
		}
		validateCode(*out, strings.TrimSpace(*machineID))
	default:
		failf("unknown mode: %s", *mode)
	}
}

func generateKey(keyFile string, force bool) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		failf("generate key failed: %v", err)
	}

	if keyFile == "" {
		keyFile = filepath.Join("secrets", "ed25519_key")
	}

	privPath := keyFile + ".priv"
	pubPath := keyFile + ".pub"
	if !force {
		for _, path := range []string{privPath, pubPath} {
			if _, err := os.Stat(path); err == nil {
				failf("refusing to overwrite existing key file: %s", path)
			}
		}
	}

	if err := os.MkdirAll(filepath.Dir(privPath), 0700); err != nil && filepath.Dir(privPath) != "." {
		failf("create key directory failed: %v", err)
	}
	if err := os.WriteFile(privPath, priv, 0600); err != nil {
		failf("save private key failed: %v", err)
	}
	if err := os.WriteFile(pubPath, []byte(hex.EncodeToString(pub)), 0644); err != nil {
		failf("save public key failed: %v", err)
	}

	fmt.Printf("private_key=%s\n", privPath)
	fmt.Printf("public_key=%s\n", pubPath)
	fmt.Printf("public_key_hex=%s\n", hex.EncodeToString(pub))
	fmt.Println("build_ldflags=-X etl-flow/internal/license.publicKeyHex=<public_key_hex>")
}

func generateActivation(customer, activationID, machineID string, validHours int, licenseExpires, out, keyFile string, allowAnyMachine bool) {
	if validHours <= 0 {
		failf("-valid-hours must be greater than zero")
	}
	if machineID == "" && !allowAnyMachine {
		failf("-machine is required. Use -allow-any-machine only for legacy test activations.")
	}

	priv := loadPrivateKey(keyFile)
	now := time.Now()
	if activationID == "" {
		activationID = fmt.Sprintf("ACT-%s-%04d", now.Format("20060102"), 1)
	}

	nonce := make([]byte, 16)
	if _, err := rand.Read(nonce); err != nil {
		failf("generate nonce failed: %v", err)
	}

	payload := license.ActivationPayload{
		Product:          "etl-flow",
		ActivationID:     activationID,
		MachineID:        machineID,
		Customer:         customer,
		IssuedAt:         now.Format(time.RFC3339),
		ExpiresAt:        now.Add(time.Duration(validHours) * time.Hour).Format(time.RFC3339),
		ValidHours:       validHours,
		Features:         []string{"flow_graph"},
		LicenseExpiresAt: licenseExpires,
		Nonce:            fmt.Sprintf("%x", nonce),
	}

	code, err := license.SignActivationPayload(payload, priv)
	if err != nil {
		failf("sign activation payload failed: %v", err)
	}

	codeBytes, err := json.MarshalIndent(code, "", "  ")
	if err != nil {
		failf("marshal activation file failed: %v", err)
	}
	if err := os.WriteFile(out, codeBytes, 0644); err != nil {
		failf("write activation file failed: %v", err)
	}

	formatted, err := license.EncodeActivationCode(code)
	if err != nil {
		failf("encode activation code failed: %v", err)
	}

	fmt.Printf("activation_file=%s\n", out)
	fmt.Printf("activation_id=%s\n", payload.ActivationID)
	fmt.Printf("machine_id=%s\n", payload.MachineID)
	fmt.Printf("issued_at=%s\n", payload.IssuedAt)
	fmt.Printf("expires_at=%s\n", payload.ExpiresAt)
	fmt.Printf("license_expires_at=%s\n", payload.LicenseExpiresAt)
	fmt.Printf("activation_code=%s\n", formatted)
}

func validateCode(codeFile, machineID string) {
	if codeFile == "" {
		failf("-out must point to an activation file in validate mode")
	}

	data, err := os.ReadFile(codeFile)
	if err != nil {
		failf("read activation file failed: %v", err)
	}

	actCode, err := license.ParseActivationCode(string(data))
	if err != nil {
		failf("parse activation code failed: %v", err)
	}
	if machineID == "" {
		machineID = actCode.Payload.MachineID
	}
	if err := license.ValidateActivationCodeForMachine(actCode, machineID); err != nil {
		failf("validate activation code failed: %v", err)
	}

	fmt.Println("activation_valid=true")
	fmt.Printf("product=%s\n", actCode.Payload.Product)
	fmt.Printf("customer=%s\n", actCode.Payload.Customer)
	fmt.Printf("machine_id=%s\n", actCode.Payload.MachineID)
	fmt.Printf("issued_at=%s\n", actCode.Payload.IssuedAt)
	fmt.Printf("expires_at=%s\n", actCode.Payload.ExpiresAt)
	fmt.Printf("features=%v\n", actCode.Payload.Features)
}

func loadPrivateKey(keyFile string) ed25519.PrivateKey {
	var paths []string
	if keyFile != "" {
		paths = append(paths, keyFile)
	}
	paths = append(paths,
		filepath.Join("secrets", "ed25519_key.priv"),
		filepath.Join("..", "secrets", "ed25519_key.priv"),
		"ed25519_key.priv",
		filepath.Join(os.Getenv("USERPROFILE"), ".etl-flow", "ed25519_key.priv"),
	)

	for _, path := range paths {
		if path == "" {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		if len(data) != ed25519.PrivateKeySize {
			failf("invalid private key length in %s: got %d bytes", path, len(data))
		}
		return ed25519.PrivateKey(data)
	}

	failf("private key not found. Run: license-gen.exe -mode genkey -key secrets\\ed25519_key")
	return nil
}

func failf(format string, args ...interface{}) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(1)
}
