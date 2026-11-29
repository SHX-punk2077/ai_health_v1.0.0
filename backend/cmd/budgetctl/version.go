package main

// version 子命令：输出 helper 二进制来源摘要（P2-10-H4 H4-B 二进制一致性证据）。
//
// 构建脚本用 -ldflags "-X main.buildStamp=<source digest>" 注入源码摘要；
// 镜像内 budgetctl version 打印的 SOURCE_DIGEST 必须与当前工作区源码摘要一致。
// --source-root 可在宿主机上重算源码摘要（算法单一来源在本文件），用于构建前
// 计算与构建后比对，避免“镜像里的二进制不是当前源码构建的”。

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

// buildStamp 由构建脚本注入；默认 dev 表示未注入（不得用于验收）。
var buildStamp = "dev"

func marshalIndentJSON(v any) ([]byte, error) { return json.MarshalIndent(v, "", "  ") }

// sourceDigest 计算 budgetctl 构建输入源码摘要。
//
// 输入固定为（相对 root）：
//   - go.mod / go.sum
//   - cmd/budgetctl/*.go（不含 _test.go）
//   - internal/ai/callcounter/*.go（不含 _test.go；budgetctl 唯一内部依赖）
//
// 算法：按相对路径排序，逐项写入 "<relpath>\x00<sha256>\x00"，再取 SHA-256 大写十六进制。
func sourceDigest(root string) (string, error) {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	var files []string
	for _, rel := range []string{"go.mod", "go.sum"} {
		full := filepath.Join(absRoot, filepath.FromSlash(rel))
		if _, err := os.Stat(full); err != nil {
			return "", fmt.Errorf("缺少构建输入 %s: %w", rel, err)
		}
		files = append(files, rel)
	}
	for _, dir := range []string{"cmd/budgetctl", "internal/ai/callcounter"} {
		entries, err := os.ReadDir(filepath.Join(absRoot, filepath.FromSlash(dir)))
		if err != nil {
			return "", fmt.Errorf("读取源码目录失败 %s: %w", dir, err)
		}
		for _, ent := range entries {
			if ent.IsDir() || !strings.HasSuffix(ent.Name(), ".go") || strings.HasSuffix(ent.Name(), "_test.go") {
				continue
			}
			files = append(files, dir+"/"+ent.Name())
		}
	}
	sort.Strings(files)
	hasher := sha256.New()
	for _, rel := range files {
		data, err := os.ReadFile(filepath.Join(absRoot, filepath.FromSlash(rel)))
		if err != nil {
			return "", fmt.Errorf("读取源码失败 %s: %w", rel, err)
		}
		sum := sha256.Sum256(data)
		fmt.Fprintf(hasher, "%s\x00%s\x00", rel, hex.EncodeToString(sum[:]))
	}
	return strings.ToUpper(hex.EncodeToString(hasher.Sum(nil))), nil
}

func cmdVersion(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("version", flag.ContinueOnError)
	asJSON := fs.Bool("json", false, "以 JSON 输出")
	sourceRoot := fs.String("source-root", "", "源码根目录（backend/），用于重算构建输入摘要")
	printDigest := fs.Bool("print-digest", false, "只输出重算的源码摘要（配合 --source-root）")
	if err := fs.Parse(args); err != nil {
		return err
	}
	computed := ""
	if strings.TrimSpace(*sourceRoot) != "" {
		digest, err := sourceDigest(*sourceRoot)
		if err != nil {
			return fmt.Errorf("version: %w", err)
		}
		computed = digest
	}
	if *printDigest {
		if computed == "" {
			return fmt.Errorf("version: --print-digest 需要 --source-root")
		}
		fmt.Fprintf(out, "SOURCE_DIGEST=%s\n", computed)
		return nil
	}
	info := map[string]any{
		"tool":         "budgetctl",
		"sourceDigest": buildStamp,
		"goVersion":    runtime.Version(),
		"platform":     runtime.GOOS + "/" + runtime.GOARCH,
	}
	if computed != "" {
		info["computedDigest"] = computed
		info["digestMatches"] = computed == buildStamp
	}
	if *asJSON {
		raw, err := marshalIndentJSON(info)
		if err != nil {
			return err
		}
		fmt.Fprintln(out, string(raw))
		return nil
	}
	fmt.Fprintf(out, "budgetctl version: sourceDigest=%s go=%s platform=%s/%s\n",
		buildStamp, runtime.Version(), runtime.GOOS, runtime.GOARCH)
	fmt.Fprintf(out, "SOURCE_DIGEST=%s\n", buildStamp)
	if computed != "" {
		fmt.Fprintf(out, "COMPUTED_SOURCE_DIGEST=%s\nDIGEST_MATCH=%t\n", computed, computed == buildStamp)
		if computed != buildStamp {
			return fmt.Errorf("version: 镜像/二进制来源摘要与当前源码不一致（binary=%s computed=%s），拒绝验收", buildStamp, computed)
		}
	}
	return nil
}
