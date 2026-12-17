package main

import (
	"context"
	"errors"
	"os/exec"
	"syscall"
)

// configureJava 避免 Windows 桌面应用拉起额外的控制台。
func configureJava(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
}

// requestStop 使用当前服务的 API Key 调用停止接口触发 Java 关闭钩子。
func requestStop(ctx context.Context, _ *exec.Cmd, settings Settings) error {
	apiKey, err := readAPIKey(settings.DataDir)
	if err != nil {
		return err
	}
	base := settings.serviceURL()
	err = apiRequest(ctx, base, "service/stop", apiKey, nil)
	// 只有新接口不存在时才回退，避免在鉴权或网络异常时重复发送停止请求。
	if errors.Is(err, errAPIEndpointNotFound) {
		return apiRequest(ctx, base, "stop?status=1", apiKey, nil)
	}
	return err
}
