package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/Syerain/dnappcli/internal/client"
	"github.com/Syerain/dnappcli/internal/model"

	"github.com/spf13/cobra"
)

// signoutCmd 对应 POST /api/v1/user/signout。
var signoutCmd = &cobra.Command{
	Use:   "signout",
	Short: "退出登录（吊销当前会话的 refresh_token）",
	Long:  "读取 data.yaml 中的 access_token 与 refresh_token，调用 POST /api/v1/user/signout 吊销当前会话的 refresh_token。接口幂等，重复退出不会失败。成功后本地 refresh_token 被清除；access_token 无黑名单机制，存活至自身过期（约15分钟）。",
	RunE:  runSignout,
}

func init() {
	RootCmd.AddCommand(signoutCmd)
}

func runSignout(cmd *cobra.Command, args []string) error {
	return DoSignout(ServerURL())
}

// DoSignout 执行退出逻辑，供 REPL 和 Cobra 命令共用。
func DoSignout(serverURL string) error {
	td, err := LoadTokenData()
	if err != nil {
		return err
	}
	if td.RefreshToken == "" {
		return fmt.Errorf("%s 中缺少 refresh_token，请先执行 login", tokenFilePath)
	}

	// session 为预留字段：server 要求省略或为空数组，显式传空以对齐契约。
	body := model.SignoutBody{
		RefreshToken: td.RefreshToken,
		Session:      []string{},
	}

	ctx := context.Background()
	c := client.New(serverURL)
	code, respBody, err := c.PostJSON(ctx, "/api/v1/user/signout", td.AccessToken, body)
	if err != nil {
		return fmt.Errorf("signout request failed: %w", err)
	}

	fmt.Printf("HTTP %d\n", code)

	if code == http.StatusOK {
		// 与 server 语义对齐：refresh_token 已吊销，立即清除本地副本以防重放误用；
		// access_token 保留（存活至自身过期，≤15m，服务端无黑名单无法提前吊销）。
		if serr := SaveTokenData(td.AccessToken, ""); serr != nil {
			return fmt.Errorf("update %s: %w", tokenFilePath, serr)
		}
		fmt.Println("已退出登录：refresh_token 已吊销并从 data.yaml 清除")
		fmt.Println("（access_token 仍可用至其自身过期，约15分钟）")
		return nil
	}

	// 非 200：按统一错误外壳打印
	var resp model.Response
	if jerr := json.Unmarshal(respBody, &resp); jerr == nil {
		fmt.Printf("message: %s\n", resp.Message)
	} else {
		fmt.Printf("body: %s\n", string(respBody))
	}
	if code == http.StatusUnauthorized {
		fmt.Println("access_token 可能已过期（约15分钟），可执行 refresh 换发新 token 后重试")
	}
	return nil
}
