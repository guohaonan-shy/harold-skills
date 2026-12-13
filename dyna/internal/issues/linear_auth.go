package issues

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

	"golang.org/x/sys/unix"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/home"
)

const (
	// LinearAPIKeyEnv is the environment variable holding a Linear personal API key.
	LinearAPIKeyEnv = "LINEAR_API_KEY"
	// LinearKeychainService is the OS keychain service name used by dyna for Linear credentials.
	LinearKeychainService = "dyna-linear"
	// LinearKeychainAccount is the OS keychain account name used by dyna for the Linear personal API key.
	LinearKeychainAccount = "linear-api-key"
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
				return "", fmt.Errorf("未找到 secret-tool，无法读取 Linux 钥匙串（可改为设置环境变量 %s）", LinearAPIKeyEnv)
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
		return "", fmt.Errorf("当前系统 %s 不支持系统钥匙串（请设置环境变量 %s）", runtime.GOOS, LinearAPIKeyEnv)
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
		cmd := exec.Command("secret-tool", "store", "--label=dyna Linear API key", "service", service, "account", account)
		cmd.Stdin = strings.NewReader(secret)
		var errb bytes.Buffer
		cmd.Stderr = &errb
		if err := cmd.Run(); err != nil {
			if errors.Is(err, exec.ErrNotFound) {
				return fmt.Errorf("未找到 secret-tool，无法写入 Linux 钥匙串（可改为设置环境变量 %s）", LinearAPIKeyEnv)
			}
			return fmt.Errorf("写入 Linux 钥匙串失败：%s", strings.TrimSpace(errb.String()))
		}
		return nil
	default:
		return fmt.Errorf("当前系统 %s 不支持系统钥匙串（请设置环境变量 %s）", runtime.GOOS, LinearAPIKeyEnv)
	}
}

// ResolveLinearAPIKey returns the Linear personal API key: LINEAR_API_KEY env var first,
// then the OS keychain entry saved by `dyna issues login --linear`.
func ResolveLinearAPIKey(env home.Env, kr Keyring) (string, error) {
	if env != nil {
		if v := strings.TrimSpace(env(LinearAPIKeyEnv)); v != "" {
			return v, nil
		}
	}
	if kr == nil {
		kr = OSKeyring{}
	}
	v, err := kr.Get(LinearKeychainService, LinearKeychainAccount)
	if err == nil && strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v), nil
	}
	if err != nil && !errors.Is(err, ErrSecretNotFound) {
		return "", fmt.Errorf("读取系统钥匙串里的 Linear API key 失败：%v（也可设置环境变量 %s）", err, LinearAPIKeyEnv)
	}
	return "", fmt.Errorf("未找到 Linear API key：请先到 Linear 的 Settings › Security & access › Personal API keys 创建 personal API key，然后运行 dyna issues login --linear（或设置环境变量 %s）", LinearAPIKeyEnv)
}

func readSecretFromStdin(r io.Reader, promptOut io.Writer) (string, error) {
	if r == nil {
		r = os.Stdin
	}
	if f, ok := r.(*os.File); ok {
		fd := int(f.Fd())
		if termios, err := unix.IoctlGetTermios(fd, ioctlReadTermios); err == nil {
			if promptOut != nil {
				fmt.Fprint(promptOut, "Linear Personal API key: ")
			}
			noEcho := *termios
			noEcho.Lflag &^= unix.ECHO
			_ = unix.IoctlSetTermios(fd, ioctlWriteTermios, &noEcho)
			defer func() {
				_ = unix.IoctlSetTermios(fd, ioctlWriteTermios, termios)
				if promptOut != nil {
					fmt.Fprintln(promptOut)
				}
			}()
			line, readErr := bufio.NewReader(f).ReadString('\n')
			if readErr != nil && !errors.Is(readErr, io.EOF) {
				return "", readErr
			}
			return strings.TrimSpace(line), nil
		}
	}
	b, err := io.ReadAll(r)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(b)), nil
}
