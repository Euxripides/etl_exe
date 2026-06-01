package main

import (
	"crypto/ed25519"
	"crypto/rand"
	_ "embed"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"etl-flow/internal/license"
)

//go:embed index.html
var indexHTML string

func main() {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		fmt.Fprintf(os.Stderr, "无法启动服务: %v\n", err)
		os.Exit(1)
	}
	port := ln.Addr().(*net.TCPAddr).Port

	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte(indexHTML))
	})

	http.HandleFunc("/api/generate", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			json.NewEncoder(w).Encode(map[string]interface{}{"ok": false, "error": "仅支持POST"})
			return
		}

		var req struct {
			Customer        string `json:"customer"`
			MachineID       string `json:"machine_id"`
			ValidHours      int    `json:"valid_hours"`
			LicenseExpires  string `json:"license_expires"`
			AllowAnyMachine bool   `json:"allow_any_machine"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]interface{}{"ok": false, "error": "请求格式错误"})
			return
		}

		if req.Customer == "" {
			req.Customer = "Test User"
		}
		if req.ValidHours <= 0 {
			req.ValidHours = 8760
		}
		if req.LicenseExpires == "" {
			req.LicenseExpires = "2099-12-31T23:59:59+08:00"
		}
		if req.MachineID == "" && !req.AllowAnyMachine {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]interface{}{"ok": false, "error": "请输入机器码，或勾选「不绑定机器码」"})
			return
		}

		priv := loadPrivateKey()
		now := time.Now()
		activationID := fmt.Sprintf("ACT-%s-%04d", now.Format("20060102"), 1)

		nonce := make([]byte, 16)
		rand.Read(nonce)

		payload := license.ActivationPayload{
			Product:          "etl-flow",
			ActivationID:     activationID,
			MachineID:        req.MachineID,
			Customer:         req.Customer,
			IssuedAt:         now.Format(time.RFC3339),
			ExpiresAt:        now.Add(time.Duration(req.ValidHours) * time.Hour).Format(time.RFC3339),
			ValidHours:       req.ValidHours,
			Features:         []string{"flow_graph"},
			LicenseExpiresAt: req.LicenseExpires,
			Nonce:            fmt.Sprintf("%x", nonce),
		}

		code, err := license.SignActivationPayload(payload, priv)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]interface{}{"ok": false, "error": fmt.Sprintf("签名失败: %v", err)})
			return
		}

		outDir := filepath.Join(exeDir(), "output")
		outFile := filepath.Join(outDir, activationID+".act")
		os.MkdirAll(outDir, 0755)
		codeBytes, _ := json.MarshalIndent(code, "", "  ")
		os.WriteFile(outFile, codeBytes, 0644)

		formatted, _ := license.EncodeActivationCode(code)

		json.NewEncoder(w).Encode(map[string]interface{}{
			"ok":                 true,
			"activation_code":    formatted,
			"activation_id":      activationID,
			"customer":           req.Customer,
			"machine_id":         req.MachineID,
			"issued_at":          payload.IssuedAt,
			"expires_at":         payload.ExpiresAt,
			"license_expires_at": payload.LicenseExpiresAt,
			"file":               outFile,
		})
	})

	fmt.Printf("激活码生成工具已启动: http://127.0.0.1:%d\n", port)

	openBrowser(fmt.Sprintf("http://127.0.0.1:%d", port))

	http.Serve(ln, nil)
}

func loadPrivateKey() ed25519.PrivateKey {
	exePath, _ := os.Executable()
	exeDir := filepath.Dir(exePath)

	paths := []string{
		filepath.Join(exeDir, "secrets", "ed25519_key.priv"),
		filepath.Join(exeDir, "..", "secrets", "ed25519_key.priv"),
		"secrets\\ed25519_key.priv",
		"ed25519_key.priv",
		filepath.Join(os.Getenv("USERPROFILE"), ".etl-flow", "ed25519_key.priv"),
	}

	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		if len(data) == ed25519.PrivateKeySize {
			return ed25519.PrivateKey(data)
		}
	}

	fmt.Fprintf(os.Stderr, `
未找到私钥文件 (ed25519_key.priv)

请先运行: license-gen.exe -mode genkey -key secrets\ed25519_key
或将 ed25519_key.priv 放置在以下位置之一:
  - 当前目录
  - secrets\ed25519_key.priv
  - %%USERPROFILE%%\.etl-flow\ed25519_key.priv
`)
	os.Exit(1)
	return nil
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	if err := cmd.Start(); err != nil {
		fmt.Printf("请手动打开浏览器访问: %s\n", url)
	}
	fmt.Println("浏览器已打开，如未弹出请手动访问上述地址。")
	fmt.Println("按 Ctrl+C 或关闭此窗口退出。")
	fmt.Println()
	fmt.Printf("激活文件输出目录: %s\n", filepath.Join(exeDir(), "output"))
}

func exeDir() string {
	exePath, _ := os.Executable()
	return filepath.Dir(exePath)
}

func init() {
	// suppress the import warning
	_ = strings.Join
}
