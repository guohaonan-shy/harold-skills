package research

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/home"
)

const (
	// APIKeyEnv is the environment variable holding a Monid API key.
	APIKeyEnv = "MONID_API_KEY"
	// APIBaseURLEnv overrides the default Monid API base URL.
	APIBaseURLEnv = "MONID_API_BASE_URL"
	// DefaultBaseURL is the production Monid API base URL.
	DefaultBaseURL = "https://api.monid.ai"
	// KeychainService is the OS keychain service name used by dyna for Monid credentials.
	KeychainService = "dyna-monid"
	// KeychainAccount is the OS keychain account name used by dyna for the Monid API key.
	KeychainAccount = "monid-api-key"
)

// ErrSecretNotFound is returned by Keyring.Get when no secret is stored for the given service and account.
var ErrSecretNotFound = errors.New("secret not found")

// Keyring abstracts reading and writing secrets in the OS keychain so tests can inject an in-memory store.
type Keyring interface {
	Get(service, account string) (string, error)
	Set(service, account, secret string) error
}

// OSKeyring accesses the native OS keychain (macOS security CLI / Linux secret-tool).
type OSKeyring struct{}

// Get reads a secret from the OS keychain.
func (OSKeyring) Get(service, account string) (string, error) {
	switch runtime.GOOS {
	case "darwin":
		cmd := exec.Command("security", "find-generic-password", "-s", service, "-a", account, "-w")
		var out, errb bytes.Buffer
		cmd.Stdout = &out
		cmd.Stderr = &errb
		if err := cmd.Run(); err != nil {
			var exitErr *exec.ExitError
			if errors.As(err, &exitErr) && exitErr.ExitCode() == 44 {
				return "", ErrSecretNotFound
			}
			if strings.Contains(errb.String(), "could not be found") {
				return "", ErrSecretNotFound
			}
			return "", fmt.Errorf("读取 macOS 钥匙串失败：%s", strings.TrimSpace(errb.String()))
		}
		return strings.TrimSpace(out.String()), nil
	case "linux":
		cmd := exec.Command("secret-tool", "lookup", "service", service, "account", account)
		var out, errb bytes.Buffer
		cmd.Stdout = &out
		cmd.Stderr = &errb
		if err := cmd.Run(); err != nil {
			if errors.Is(err, exec.ErrNotFound) {
				return "", fmt.Errorf("未找到 secret-tool，无法读取 Linux 钥匙串（可改为设置环境变量 %s）", APIKeyEnv)
			}
			if strings.TrimSpace(out.String()) == "" && strings.TrimSpace(errb.String()) == "" {
				return "", ErrSecretNotFound
			}
			return "", fmt.Errorf("读取 Linux 钥匙串失败：%s", strings.TrimSpace(errb.String()))
		}
		v := strings.TrimSpace(out.String())
		if v == "" {
			return "", ErrSecretNotFound
		}
		return v, nil
	default:
		return "", fmt.Errorf("当前系统 %s 不支持系统钥匙串（请设置环境变量 %s）", runtime.GOOS, APIKeyEnv)
	}
}

// Set stores a secret in the OS keychain without exposing it on the process command line.
func (OSKeyring) Set(service, account, secret string) error {
	switch runtime.GOOS {
	case "darwin":
		// Use interactive mode (-i) via stdin so the secret never appears in `ps` arguments.
		line := fmt.Sprintf("add-generic-password -U -s %s -a %s -w %s\n",
			strconv.Quote(service), strconv.Quote(account), strconv.Quote(secret))
		cmd := exec.Command("security", "-i")
		cmd.Stdin = strings.NewReader(line)
		var out, errb bytes.Buffer
		cmd.Stdout = &out
		cmd.Stderr = &errb
		if err := cmd.Run(); err != nil {
			msg := strings.TrimSpace(errb.String())
			if msg == "" {
				msg = err.Error()
			}
			return fmt.Errorf("写入 macOS 钥匙串失败：%s", msg)
		}
		return nil
	case "linux":
		cmd := exec.Command("secret-tool", "store", "--label=dyna Monid API key", "service", service, "account", account)
		cmd.Stdin = strings.NewReader(secret)
		var errb bytes.Buffer
		cmd.Stderr = &errb
		if err := cmd.Run(); err != nil {
			if errors.Is(err, exec.ErrNotFound) {
				return fmt.Errorf("未找到 secret-tool，无法写入 Linux 钥匙串（可改为设置环境变量 %s）", APIKeyEnv)
			}
			return fmt.Errorf("写入 Linux 钥匙串失败：%s", strings.TrimSpace(errb.String()))
		}
		return nil
	default:
		return fmt.Errorf("当前系统 %s 不支持系统钥匙串（请设置环境变量 %s）", runtime.GOOS, APIKeyEnv)
	}
}

// ResolveAPIKey returns the Monid API key: MONID_API_KEY env var first,
// then the OS keychain entry saved by `dyna research login`.
func ResolveAPIKey(env home.Env, kr Keyring) (string, error) {
	if env != nil {
		if v := strings.TrimSpace(env(APIKeyEnv)); v != "" {
			return v, nil
		}
	}
	if kr == nil {
		kr = OSKeyring{}
	}
	v, err := kr.Get(KeychainService, KeychainAccount)
	if err == nil && strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v), nil
	}
	if err != nil && !errors.Is(err, ErrSecretNotFound) {
		return "", fmt.Errorf("读取系统钥匙串里的 Monid API key 失败：%v（也可设置环境变量 %s）", err, APIKeyEnv)
	}
	return "", fmt.Errorf("未找到 Monid API key：请运行 dyna research login 写入系统钥匙串，或设置环境变量 %s", APIKeyEnv)
}

// ResolveBaseURL returns the Monid API base URL, honoring MONID_API_BASE_URL when set.
func ResolveBaseURL(env home.Env) string {
	if env != nil {
		if v := strings.TrimRight(strings.TrimSpace(env(APIBaseURLEnv)), "/"); v != "" {
			return v
		}
	}
	return DefaultBaseURL
}

func readSecretFromStdin(r io.Reader, promptOut io.Writer) (string, error) {
	if r == nil {
		r = os.Stdin
	}
	if f, ok := r.(*os.File); ok {
		if secret, handled, err := readSecretTTY(f, promptOut); handled {
			return secret, err
		}
	}
	b, err := io.ReadAll(r)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(b)), nil
}

func readLineFromFile(f *os.File) (string, error) {
	line, err := bufio.NewReader(f).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	return strings.TrimSpace(line), nil
}
