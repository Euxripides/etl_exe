package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"etl-flow/internal/license"
)

func main() {
	mode := flag.String("mode", "activation", "Mode: activation, genkey, validate")
	customer := flag.String("customer", "测试用户", "客户名称")
	activationID := flag.String("activation-id", "", "激活码ID")
	validHours := flag.Int("valid-hours", 1, "激活码有效小时数")
	licenseExpires := flag.String("license-expires", "2099-12-31T23:59:59+08:00", "授权过期时间")
	out := flag.String("out", "activation.act", "输出文件路径")
	keyFile := flag.String("key", "", "私钥文件路径")
	codeFile := flag.String("code", "", "激活码文件路径（validate模式用）")
	flag.Parse()

	switch *mode {
	case "genkey":
		generateKey(*keyFile)
	case "activation":
		generateActivation(*customer, *activationID, *validHours, *licenseExpires, *out, *keyFile)
	case "validate":
		validateCode(*codeFile)
	default:
		fmt.Println("未知模式:", *mode)
		os.Exit(1)
	}
}

func generateKey(keyFile string) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		fmt.Fprintf(os.Stderr, "生成密钥失败: %v\n", err)
		os.Exit(1)
	}

	if keyFile == "" {
		keyFile = "ed25519_key"
	}

	privPath := keyFile + ".priv"
	if err := os.WriteFile(privPath, priv, 0600); err != nil {
		fmt.Fprintf(os.Stderr, "保存私钥失败: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("私钥已保存: %s\n", privPath)

	pubPath := keyFile + ".pub"
	if err := os.WriteFile(pubPath, pub, 0644); err != nil {
		fmt.Fprintf(os.Stderr, "保存公钥失败: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("公钥已保存: %s\n", pubPath)
	fmt.Printf("公钥Hex: %x\n", pub)
	fmt.Println("将公钥字节数组复制到 verify.go 中的 publicKey 变量")
}

func generateActivation(customer, activationID string, validHours int, licenseExpires, out, keyFile string) {
	var priv ed25519.PrivateKey
	if keyFile != "" {
		data, err := os.ReadFile(keyFile)
		if err != nil {
			fmt.Fprintf(os.Stderr, "读取私钥失败: %v\n", err)
			os.Exit(1)
		}
		priv = ed25519.PrivateKey(data)
	} else {
		defaultPaths := []string{
			"ed25519_key.priv",
			"../ed25519_key.priv",
			filepath.Join(os.Getenv("USERPROFILE"), ".etl-flow", "ed25519_key.priv"),
		}
		for _, p := range defaultPaths {
			data, err := os.ReadFile(p)
			if err == nil {
				priv = ed25519.PrivateKey(data)
				break
			}
		}
		if priv == nil {
			_, priv, _ = ed25519.GenerateKey(rand.Reader)
			fmt.Println("警告: 未找到私钥文件，使用临时生成密钥（测试用）")
		}
	}

	if activationID == "" {
		activationID = fmt.Sprintf("ACT-%s-%04d", time.Now().Format("20060102"), 1)
	}

	now := time.Now()
	nonce := make([]byte, 16)
	rand.Read(nonce)

	payload := license.ActivationPayload{
		Product:          "etl-flow",
		ActivationID:     activationID,
		Customer:         customer,
		IssuedAt:         now.Format(time.RFC3339),
		ExpiresAt:        now.Add(time.Duration(validHours) * time.Hour).Format(time.RFC3339),
		ValidHours:       validHours,
		Features:         []string{"flow_graph"},
		LicenseExpiresAt: licenseExpires,
		Nonce:            fmt.Sprintf("%x", nonce),
	}

	payloadBytes, _ := json.Marshal(payload)
	sig := ed25519.Sign(priv, payloadBytes)

	signature := fmt.Sprintf("%x", sig)

	code := license.ActivationCode{
		Payload:   payload,
		Signature: signature,
	}

	codeBytes, _ := json.MarshalIndent(code, "", "  ")
	if err := os.WriteFile(out, codeBytes, 0644); err != nil {
		fmt.Fprintf(os.Stderr, "写入激活文件失败: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("激活码: ETL-ACT-%s\n", signature[:16])
	fmt.Printf("签发时间: %s\n", payload.IssuedAt)
	fmt.Printf("过期时间: %s\n", payload.ExpiresAt)
	fmt.Printf("有效时长: %d 小时\n", validHours)
	fmt.Printf("客户名称: %s\n", customer)
	fmt.Printf("激活文件: %s\n", out)
}

func validateCode(codeFile string) {
	if codeFile == "" {
		fmt.Fprintln(os.Stderr, "请指定激活码文件路径")
		os.Exit(1)
	}

	data, err := os.ReadFile(codeFile)
	if err != nil {
		fmt.Fprintf(os.Stderr, "读取文件失败: %v\n", err)
		os.Exit(1)
	}

	actCode, err := license.ParseActivationCode(string(data))
	if err != nil {
		fmt.Fprintf(os.Stderr, "解析激活码失败: %v\n", err)
		os.Exit(1)
	}

	store := license.NewStore(".")
	if err := store.ValidateActivationCode(actCode); err != nil {
		fmt.Fprintf(os.Stderr, "验证失败: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("激活码有效")
	fmt.Printf("  产品: %s\n", actCode.Payload.Product)
	fmt.Printf("  客户: %s\n", actCode.Payload.Customer)
	fmt.Printf("  签发: %s\n", actCode.Payload.IssuedAt)
	fmt.Printf("  过期: %s\n", actCode.Payload.ExpiresAt)
	fmt.Printf("  功能: %v\n", actCode.Payload.Features)
}
