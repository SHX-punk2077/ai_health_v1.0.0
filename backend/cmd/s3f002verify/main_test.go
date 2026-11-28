package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunExitCodes(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "absent.json")
	invalid := filepath.Join(dir, "invalid.json")
	if err := os.WriteFile(invalid, []byte("{"), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	ledger := filepath.Join(dir, "ledger.jsonl")

	cases := []struct {
		name string
		args []string
		want int
		msg  string
	}{
		{"epoch缺失", []string{"-epoch", missing, "-ledger", ledger}, 3, "IO:"},
		{"非法JSON", []string{"-epoch", invalid, "-ledger", ledger}, 1, "FAIL:"},
		{"非法参数", []string{"-nope"}, 2, ""},
		{"位置参数", []string{"extra"}, 2, "不支持位置参数"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out, errb bytes.Buffer
			code := run(tc.args, &out, &errb)
			if code != tc.want {
				t.Fatalf("want exit %d, got %d (stdout=%q stderr=%q)", tc.want, code, out.String(), errb.String())
			}
			if tc.msg != "" && !strings.Contains(out.String()+errb.String(), tc.msg) {
				t.Fatalf("missing %q in output %q", tc.msg, out.String()+errb.String())
			}
			if _, err := os.Stat(missing); !os.IsNotExist(err) {
				t.Fatalf("验证器不得创建 epoch")
			}
		})
	}
}
