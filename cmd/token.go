package cmd

import (
	"fmt"
	"os"

	"github.com/Syerain/dnappcli/internal/model"

	"gopkg.in/yaml.v3"
)

// tokenFilePath 是 access/refresh token 保存的文件名（与 login 命令写入一致）。
const tokenFilePath = "data.yaml"

// LoadTokenData 从 data.yaml 读取 token。文件不存在或为空时返回 error。
func LoadTokenData() (*model.TokenData, error) {
	data, err := os.ReadFile(tokenFilePath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("未找到 %s，请先执行 login", tokenFilePath)
		}
		return nil, fmt.Errorf("读取 %s 失败: %w", tokenFilePath, err)
	}

	var td model.TokenData
	if err := yaml.Unmarshal(data, &td); err != nil {
		return nil, fmt.Errorf("解析 %s 失败: %w", tokenFilePath, err)
	}
	if td.AccessToken == "" {
		return nil, fmt.Errorf("%s 中缺少 access_token，请先执行 login", tokenFilePath)
	}
	return &td, nil
}

// ResolveUsername 决定本次请求路径使用的 username：
// 优先显式指定（--username），其次 data.yaml 中 login 保存的值。
func ResolveUsername(explicit string, td *model.TokenData) (string, error) {
	if explicit != "" {
		return explicit, nil
	}
	if td != nil && td.Username != "" {
		return td.Username, nil
	}
	return "", fmt.Errorf("缺少 username：请先执行 login，或用 --username 显式指定")
}

// loadStoredUsername 宽松读取 data.yaml 已保存的 username（不校验 token，供覆写时保留）。
func loadStoredUsername() string {
	data, err := os.ReadFile(tokenFilePath)
	if err != nil {
		return ""
	}
	var td model.TokenData
	if err := yaml.Unmarshal(data, &td); err != nil {
		return ""
	}
	return td.Username
}

// SaveTokenData 将 access/refresh token 写入 data.yaml，保留已保存的 username。
func SaveTokenData(accessToken, refreshToken string) error {
	return SaveTokenDataFull(loadStoredUsername(), accessToken, refreshToken)
}

// SaveTokenDataFull 将 username 与 token 对写入 data.yaml。
func SaveTokenDataFull(username, accessToken, refreshToken string) error {
	td := model.TokenData{
		Username:     username,
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
	}
	raw, err := yaml.Marshal(&td)
	if err != nil {
		return fmt.Errorf("marshal yaml: %w", err)
	}
	if err := os.WriteFile(tokenFilePath, raw, 0600); err != nil {
		return fmt.Errorf("write %s: %w", tokenFilePath, err)
	}
	return nil
}
