// Command packtool prepares third-party notices and normalizes executable modes
// in unsigned fnpack archives produced on Windows. Signed archives are refused.
package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/md5" // fnpack's app.tgz checksum format, not an authentication mechanism.
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

type entry struct {
	header tar.Header
	data   []byte
}

func readTar(r io.Reader) ([]entry, error) {
	tr := tar.NewReader(r)
	out := []entry{}
	for {
		h, e := tr.Next()
		if e == io.EOF {
			return out, nil
		}
		if e != nil {
			return nil, e
		}
		data, e := io.ReadAll(tr)
		if e != nil {
			return nil, e
		}
		out = append(out, entry{*h, data})
	}
}
func writeTar(entries []entry) ([]byte, error) {
	var out bytes.Buffer
	tw := tar.NewWriter(&out)
	for _, v := range entries {
		h := v.header
		data := v.data
		h.Mode = 0644
		name := strings.TrimPrefix(h.Name, "./")
		if h.Typeflag == tar.TypeDir {
			h.Mode = 0755
		} else if strings.HasPrefix(name, "cmd/") || name == "bin/lumotionflow" {
			h.Mode = 0755
		}
		if strings.HasPrefix(name, "cmd/") || strings.HasSuffix(name, ".sh") {
			data = bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
		}
		h.Size = int64(len(data))
		if e := tw.WriteHeader(&h); e != nil {
			return nil, e
		}
		if _, e := tw.Write(data); e != nil {
			return nil, e
		}
	}
	if e := tw.Close(); e != nil {
		return nil, e
	}
	return out.Bytes(), nil
}
func normalize(data []byte) ([]byte, error) {
	compressedOuter := len(data) >= 2 && data[0] == 0x1f && data[1] == 0x8b
	if compressedOuter {
		reader, e := gzip.NewReader(bytes.NewReader(data))
		if e != nil {
			return nil, e
		}
		data, e = io.ReadAll(reader)
		reader.Close()
		if e != nil {
			return nil, e
		}
	}
	outer, e := readTar(bytes.NewReader(data))
	if e != nil {
		return nil, e
	}
	appIndex, manifestIndex := -1, -1
	for i, v := range outer {
		name := strings.TrimPrefix(v.header.Name, "./")
		if strings.HasPrefix(name, "META-INF/") {
			return nil, errors.New("拒绝修改带签名元数据的安装包，请在 Linux 上按正确权限重新构建签名包")
		}
		if name == "app.tgz" {
			appIndex = i
		}
		if name == "manifest" {
			manifestIndex = i
		}
	}
	if appIndex < 0 || manifestIndex < 0 {
		return nil, errors.New("安装包缺少 app.tgz 或 manifest")
	}
	gz, e := gzip.NewReader(bytes.NewReader(outer[appIndex].data))
	if e != nil {
		return nil, e
	}
	inner, e := readTar(gz)
	gz.Close()
	if e != nil {
		return nil, e
	}
	for _, v := range inner {
		if strings.Contains(v.header.Name, "server.mjs") {
			return nil, errors.New("安装包仍包含 Node 后端")
		}
	}
	app, e := writeTar(inner)
	if e != nil {
		return nil, e
	}
	var compressed bytes.Buffer
	zw := gzip.NewWriter(&compressed)
	if _, e = zw.Write(app); e != nil {
		return nil, e
	}
	if e = zw.Close(); e != nil {
		return nil, e
	}
	outer[appIndex].data = compressed.Bytes()
	sum := md5.Sum(compressed.Bytes())
	lines := strings.Split(strings.ReplaceAll(string(outer[manifestIndex].data), "\r\n", "\n"), "\n")
	found := false
	for i, line := range lines {
		pair := strings.SplitN(line, "=", 2)
		if len(pair) == 2 && strings.TrimSpace(pair[0]) == "checksum" {
			lines[i] = "checksum = " + hex.EncodeToString(sum[:])
			found = true
		}
	}
	if !found {
		return nil, errors.New("安装包缺少 fnpack 校验值")
	}
	outer[manifestIndex].data = []byte(strings.Join(lines, "\n"))
	result, e := writeTar(outer)
	if e != nil {
		return nil, e
	}
	if compressedOuter {
		var output bytes.Buffer
		w := gzip.NewWriter(&output)
		if _, e = w.Write(result); e != nil {
			return nil, e
		}
		if e = w.Close(); e != nil {
			return nil, e
		}
		return output.Bytes(), nil
	}
	return result, nil
}
func notices(file string) error {
	executable := "go"
	if runtime.GOOS == "windows" {
		executable += ".exe"
	}
	cmd := exec.Command(filepath.Join(runtime.GOROOT(), "bin", executable), "list", "-m", "-json", "all")
	data, e := cmd.CombinedOutput()
	if e != nil {
		return fmt.Errorf("go list modules: %w: %s", e, data)
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	var out strings.Builder
	out.WriteString("Lumotion Flow Go + SQLite — third-party notices\n\nVersions are pinned in backend/go.mod and backend/go.sum.\n\n")
	sdk, e := os.ReadFile(filepath.Join(runtime.GOROOT(), "LICENSE"))
	if e != nil {
		return e
	}
	out.WriteString("=== Go runtime ===\n" + string(sdk) + "\n\n")
	for {
		var m struct {
			Path, Version, Dir string
			Main               bool
		}
		if e = dec.Decode(&m); e == io.EOF {
			break
		}
		if e != nil {
			return e
		}
		if m.Main {
			continue
		}
		if m.Dir == "" {
			return fmt.Errorf("依赖模块尚未下载，请先运行 go mod download all: %s@%s", m.Path, m.Version)
		}
		out.WriteString("=== " + m.Path + " " + m.Version + " ===\n")
		found := false
		files, e := os.ReadDir(m.Dir)
		if e != nil {
			return e
		}
		for _, v := range files {
			name := strings.ToUpper(v.Name())
			if !v.IsDir() && (strings.HasPrefix(name, "LICENSE") || strings.HasPrefix(name, "COPYING") || strings.HasPrefix(name, "NOTICE") || name == "AUTHORS") {
				text, e := os.ReadFile(filepath.Join(m.Dir, v.Name()))
				if e != nil {
					return e
				}
				out.WriteString("--- " + v.Name() + " ---\n" + string(text) + "\n")
				found = true
			}
		}
		if !found {
			return fmt.Errorf("缺少第三方许可证: %s", m.Path)
		}
		out.WriteString("\n")
	}
	return os.WriteFile(file, []byte(out.String()), 0644)
}
func main() {
	notice := flag.String("notices", "", "生成第三方许可证")
	fix := flag.String("fix", "", "规范未签名 FPK 权限")
	flag.Parse()
	var e error
	if *notice != "" {
		e = notices(*notice)
	} else if *fix != "" {
		var data []byte
		data, e = os.ReadFile(*fix)
		if e == nil {
			data, e = normalize(data)
		}
		if e == nil {
			temp := *fix + ".normalized"
			e = os.WriteFile(temp, data, 0644)
			if e == nil {
				e = os.Rename(temp, *fix)
			}
		}
	} else {
		e = errors.New("请选择 --notices 或 --fix")
	}
	if e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
