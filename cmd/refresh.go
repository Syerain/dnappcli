package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/Syerain/dnappcli/internal/client"
	"github.com/Syerain/dnappcli/internal/model"

	"github.com/spf13/cobra"
)

// refreshCmd 对应 POST /api/v1/refresh-access-token。
var refreshCmd = &cobra.Command{
	Use:   "refresh",
	Short: "用 refresh_token 换发新 token 对",
	Long:  "读取 data.yaml 中的 refresh_token，调用 POST /api/v1/refresh-access-token 换发新的 access_token 与 refresh_token。成功后旧 refresh_token 被吊销，轮换出的新 token 对写回 data.yaml。",
	RunE:  runRefresh,
}

func init() {
	RootCmd.AddCommand(refreshCmd)
}

func runRefresh(cmd *cobra.Command, args []string) error {
	return DoRefresh(ServerURL())
}

// DoRefresh 执行刷新逻辑，供 REPL 和 Cobra 命令共用。
func DoRefresh(serverURL string) error {
	td, err := LoadTokenData()
	if err != nil {
		return err
	}
	if td.RefreshToken == "" {
		return fmt.Errorf("%s 中缺少 refresh_token，请先执行 login", tokenFilePath)
	}

	body := model.RefreshAccessTokenBody{RefreshToken: td.RefreshToken}

	ctx := context.Background()
	c := client.New(serverURL)
	// 该端点为 public，无需 Authorization，token 传空。
	code, respBody, err := c.PostJSON(ctx, "/api/v1/refresh-access-token", "", body)
	if err != nil {
		return fmt.Errorf("refresh request failed: %w", err)
	}

	fmt.Printf("HTTP %d\n", code)

	if code == http.StatusOK {
		// 刷新响应形状与 login 响应一致（access_token + refresh_token）。
		var resp model.LoginResponse
		if jerr := json.Unmarshal(respBody, &resp); jerr != nil {
			return fmt.Errorf("parse refresh response: %w", jerr)
		}

		fmt.Printf("access_token:  %s\n", resp.AccessToken)
		fmt.Printf("refresh_token: %s\n", resp.RefreshToken)

		if err := SaveTokenData(resp.AccessToken, resp.RefreshToken); err != nil {
			return fmt.Errorf("save token data: %w", err)
		}
		fmt.Println("refresh_token 已轮换，新 token 对已保存到 data.yaml")
		return nil
	}

	// 非 200：按统一错误外壳打印
	var resp model.Response
	if jerr := json.Unmarshal(respBody, &resp); jerr == nil {
		fmt.Printf("message: %s\n", resp.Message)
	} else {
		fmt.Printf("body: %s\n", string(respBody))
	}

	// 服务端（>= 0.6.1-fix）的错误契约：
	//   401 details::token expired              —— refresh_token 已过期
	//   401 details::invalid token              —— 伪造/格式非法
	//   401 details::incorrect user login params —— 不在库中或已被吊销
	//   400 details::must not be null           —— refresh_token 字段缺失
	switch {
	case code == http.StatusBadRequest:
		fmt.Println("请求被服务端拒绝（refresh_token 缺失），请检查后重试")
	case code == http.StatusUnauthorized && strings.Contains(resp.Message, "token expired"):
		fmt.Println("refresh_token 已过期，请重新 login")
	case code == http.StatusUnauthorized && strings.Contains(resp.Message, "invalid token"):
		fmt.Println("refresh_token 无效（伪造或格式非法），请重新 login")
	case code == http.StatusUnauthorized:
		fmt.Println("refresh_token 不在服务端库中或已被吊销，请重新 login")
	}
	return nil
}
