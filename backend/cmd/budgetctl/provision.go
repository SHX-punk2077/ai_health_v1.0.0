package main

// provision 子命令（P2-10-H4 H4-D 卷预置的第 1-7 步，只做受控元数据预置）。
//
// 明确边界：
//   - 只接受已经存在的 named volume 挂载点，不创建目录、不创建 Epoch、不写账本；
//   - epoch 卷必须为空（已有 epoch.json 时拒绝，绝不覆盖已有 Epoch）；
//   - data 卷必须为空；发现未知文件/子目录时停止并报告；
//   - epoch 卷：root:root，目录 0755（API 需要只读遍历；文件 0555 由 init 写入）；
//   - data 卷：UID/GID 10001，目录 0700；账本/水位/anchor 文件 0600 由 API/工具写入；
//   - Linux 下要求两个目录都是独立挂载点且不是同一个卷，防止把预算文件写进镜像层。
//
// 本命令不执行首次真实预算初始化，也不允许以“预置”代替初始化。

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

func parseOwnerSpec(spec string) (uid, gid int, err error) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return 0, 0, fmt.Errorf("属主规格为空")
	}
	parts := strings.Split(spec, ":")
	if len(parts) != 2 {
		return 0, 0, fmt.Errorf("属主规格必须是 uid:gid，实际 %q", spec)
	}
	uid, err = strconv.Atoi(parts[0])
	if err != nil || uid < 0 {
		return 0, 0, fmt.Errorf("uid 非法: %q", parts[0])
	}
	gid, err = strconv.Atoi(parts[1])
	if err != nil || gid < 0 {
		return 0, 0, fmt.Errorf("gid 非法: %q", parts[1])
	}
	return uid, gid, nil
}

func dirEntryNames(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(entries))
	for _, ent := range entries {
		suffix := ""
		if ent.IsDir() {
			suffix = "/"
		}
		names = append(names, ent.Name()+suffix)
	}
	sort.Strings(names)
	return names, nil
}

func cmdProvision(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("provision", flag.ContinueOnError)
	epochDir := fs.String("epoch-dir", "", "epoch 命名卷挂载点（必填，必须是已存在的空目录）")
	dataDir := fs.String("data-dir", "", "预算数据命名卷挂载点（必填，必须是已存在的空目录）")
	exportDir := fs.String("export-dir", "", "导出包/包外锚点命名卷挂载点（可选）")
	dataOwner := fs.String("data-owner", "10001:10001", "数据卷属主 uid:gid")
	asJSON := fs.Bool("json", false, "以 JSON 输出")
	if err := fs.Parse(args); err != nil {
		return err
	}
	epochDirPath := strings.TrimSpace(*epochDir)
	dataDirPath := strings.TrimSpace(*dataDir)
	if epochDirPath == "" || dataDirPath == "" {
		return fmt.Errorf("provision: --epoch-dir 与 --data-dir 均为必填")
	}
	uid, gid, err := parseOwnerSpec(*dataOwner)
	if err != nil {
		return fmt.Errorf("provision: %w", err)
	}
	for _, dir := range []string{epochDirPath, dataDirPath} {
		info, err := os.Stat(dir)
		if err != nil {
			return fmt.Errorf("provision: 目录不可访问 %s（命名卷必须先创建并挂载）: %w", dir, err)
		}
		if !info.IsDir() {
			return fmt.Errorf("provision: %s 不是目录", dir)
		}
	}
	// 卷身份与用途：Linux 下必须是独立挂载点，且 epoch/data 不能是同一个卷。
	var warnings []string
	var epochMountID, dataMountID string
	if platformPermSemanticsSupported() {
		epochMountID, epochIsMount, err := mountInfoFor(epochDirPath)
		if err != nil {
			return fmt.Errorf("provision: 读取挂载信息失败: %w", err)
		}
		if !epochIsMount {
			return fmt.Errorf("provision: %s 不是独立挂载卷（拒绝在镜像层/宿主目录写入预算 Epoch）", epochDirPath)
		}
		dataMountID, dataIsMount, err := mountInfoFor(dataDirPath)
		if err != nil {
			return fmt.Errorf("provision: 读取挂载信息失败: %w", err)
		}
		if !dataIsMount {
			return fmt.Errorf("provision: %s 不是独立挂载卷（拒绝把运行数据写入镜像层）", dataDirPath)
		}
		if epochMountID == dataMountID {
			return fmt.Errorf("provision: epoch 与 data 指向同一个卷（mountId=%s），必须使用独立命名卷", epochMountID)
		}
	} else {
		warnings = append(warnings, "当前平台无 POSIX 挂载/权限语义：已跳过挂载点与 chmod/chown 检查，生产必须在 Linux helper 容器内预置")
	}
	if names, err := dirEntryNames(epochDirPath); err != nil {
		return fmt.Errorf("provision: 读取 epoch 卷失败: %w", err)
	} else if len(names) > 0 {
		if contains(names, epochFileName) {
			return fmt.Errorf("provision: epoch 卷已存在 %s，拒绝预置或覆盖已有 Epoch: %v", epochFileName, names)
		}
		return fmt.Errorf("provision: epoch 卷存在未知文件，停止预置: %v", names)
	}
	if names, err := dirEntryNames(dataDirPath); err != nil {
		return fmt.Errorf("provision: 读取 data 卷失败: %w", err)
	} else if len(names) > 0 {
		return fmt.Errorf("provision: data 卷非空，停止预置（可能是既有预算数据，禁止覆盖）: %v", names)
	}
	exportDirPath := strings.TrimSpace(*exportDir)
	if exportDirPath != "" {
		info, err := os.Stat(exportDirPath)
		if err != nil {
			return fmt.Errorf("provision: 导出卷目录不可访问 %s: %w", exportDirPath, err)
		}
		if !info.IsDir() {
			return fmt.Errorf("provision: %s 不是目录", exportDirPath)
		}
		names, err := dirEntryNames(exportDirPath)
		if err != nil {
			return fmt.Errorf("provision: 读取导出卷失败: %w", err)
		}
		allowed := map[string]bool{"packages/": true, "anchors/": true}
		for _, name := range names {
			if !allowed[name] {
				return fmt.Errorf("provision: 导出卷存在未知内容，停止预置: %v", names)
			}
		}
	}

	// 权限与属主（仅 POSIX 平台）。任何设置失败都 fail-closed。
	epochOwner := "0:0"
	if platformPermSemanticsSupported() {
		if os.Geteuid() != 0 {
			return fmt.Errorf("provision: 预置必须由 root 执行（helper 容器默认 root），当前 euid=%d", os.Geteuid())
		}
		if err := os.Chmod(epochDirPath, 0o755); err != nil {
			return fmt.Errorf("provision: 设置 epoch 卷权限失败: %w", err)
		}
		if err := chownPath(epochDirPath, 0, 0); err != nil {
			return fmt.Errorf("provision: 设置 epoch 卷属主失败: %w", err)
		}
		if err := os.Chmod(dataDirPath, 0o700); err != nil {
			return fmt.Errorf("provision: 设置 data 卷权限失败: %w", err)
		}
		if err := chownPath(dataDirPath, uid, gid); err != nil {
			return fmt.Errorf("provision: 设置 data 卷属主失败: %w", err)
		}
		if exportDirPath != "" {
			if err := os.Chmod(exportDirPath, 0o700); err != nil {
				return fmt.Errorf("provision: 设置导出卷权限失败: %w", err)
			}
			if err := chownPath(exportDirPath, 0, 0); err != nil {
				return fmt.Errorf("provision: 设置导出卷属主失败: %w", err)
			}
		}
	}

	// 导出卷子目录在任意平台都创建；权限/属主仅在 POSIX 平台收紧。
	if exportDirPath != "" {
		for _, sub := range []string{"packages", "anchors"} {
			full := filepath.Join(exportDirPath, sub)
			if err := os.MkdirAll(full, 0o700); err != nil {
				return fmt.Errorf("provision: 创建导出子目录失败 %s: %w", full, err)
			}
			if platformPermSemanticsSupported() {
				if err := os.Chmod(full, 0o700); err != nil {
					return fmt.Errorf("provision: 设置导出子目录权限失败: %w", err)
				}
				if err := chownPath(full, 0, 0); err != nil {
					return fmt.Errorf("provision: 设置导出子目录属主失败: %w", err)
				}
			}
		}
	}

	// 复核实际落盘结果（拒绝“设置成功”假象）。
	epochInfo, err := os.Stat(epochDirPath)
	if err != nil {
		return fmt.Errorf("provision: 复核 epoch 卷失败: %w", err)
	}
	dataInfo, err := os.Stat(dataDirPath)
	if err != nil {
		return fmt.Errorf("provision: 复核 data 卷失败: %w", err)
	}
	epochMode, dataMode := fileModeString(epochInfo), fileModeString(dataInfo)
	epochUID, epochGID := fileOwnership(epochDirPath)
	dataUID, dataGID := fileOwnership(dataDirPath)
	if platformPermSemanticsSupported() {
		if epochMode != "0755" {
			return fmt.Errorf("provision: epoch 卷权限复核失败，实际 %s（要求 0755）", epochMode)
		}
		if epochUID != 0 || epochGID != 0 {
			return fmt.Errorf("provision: epoch 卷属主复核失败，实际 %d:%d（要求 0:0）", epochUID, epochGID)
		}
		if dataMode != "0700" {
			return fmt.Errorf("provision: data 卷权限复核失败，实际 %s（要求 0700）", dataMode)
		}
		if dataUID != uid || dataGID != gid {
			return fmt.Errorf("provision: data 卷属主复核失败，实际 %d:%d（要求 %d:%d）", dataUID, dataGID, uid, gid)
		}
	} else {
		epochMode, dataMode = "SKIPPED", "SKIPPED"
		epochOwner = "SKIPPED"
	}
	for _, w := range warnings {
		fmt.Fprintf(out, "WARN: %s\n", w)
	}
	if *asJSON {
		payload := map[string]any{
			"result":             "OK",
			"epochDir":           epochDirPath,
			"epochMode":          epochMode,
			"epochOwner":         epochOwner,
			"dataDir":            dataDirPath,
			"dataMode":           dataMode,
			"dataOwner":          fmt.Sprintf("%d:%d", uid, gid),
			"exportDir":          exportDirPath,
			"epochMountId":       epochMountID,
			"dataMountId":        dataMountID,
			"permissionEnforced": platformPermSemanticsSupported(),
		}
		raw, _ := marshalIndentJSON(payload)
		fmt.Fprintln(out, string(raw))
		return nil
	}
	fmt.Fprintf(out, "PROVISION_RESULT=OK epoch_dir=%s epoch_mode=%s epoch_owner=%s\n", epochDirPath, epochMode, epochOwner)
	fmt.Fprintf(out, "DATA_DIR=%s data_mode=%s data_owner=%d:%d\n", dataDirPath, dataMode, uid, gid)
	if exportDirPath != "" {
		fmt.Fprintf(out, "EXPORT_DIR=%s subdirs=packages,anchors\n", exportDirPath)
	}
	if platformPermSemanticsSupported() {
		fmt.Fprintf(out, "PERM_ENFORCEMENT=POSIX\n")
	} else {
		fmt.Fprintf(out, "PERM_ENFORCEMENT=SKIPPED_NON_LINUX\n")
	}
	fmt.Fprintln(out, "NOTE: 预置不创建 Epoch、不写账本；首次真实初始化必须另行授权")
	return nil
}

func contains(list []string, want string) bool {
	for _, item := range list {
		if item == want {
			return true
		}
	}
	return false
}
