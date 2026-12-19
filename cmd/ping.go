package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/Syerain/dnappcli/internal/model"

	"github.com/spf13/cobra"
)

// pingCmd 对应 GET /api/v1/ping：认证心跳端点，任意登录用户可访问。
var pingCmd = &cobra.Command{
	Use:   "ping",
	Short: "服务器心跳（需登录）",
	Long:  "读取 data.yaml 中的 access_token，调用 GET /api/v1/ping。任意登录用户（user / admin）可访问，成功时返回 server ok version <版本号>，用于探活。",
	RunE:  runPing,
}

func init() {
	RootCmd.AddCommand(pingCmd)
}

func runPing(cmd *cobra.Command, args []string) error {
	td, err := LoadTokenData()
	if err != nil {
		return err
	}

	ctx := context.Background()
	c := NewClient()
	code, respBody, err := c.GetJSON(ctx, "/api/v1/ping", td.AccessToken)
	if err != nil {
		return fmt.Errorf("ping request failed: %w", err)
	}

	fmt.Printf("HTTP %d\n", code)
	if code == http.StatusOK {
		var resp model.Response
		if jerr := json.Unmarshal(respBody, &resp); jerr != nil {
			return fmt.Errorf("parse ping response: %w", jerr)
		}
		fmt.Println(resp.Message)
		return nil
	}
	printErrorResponse(respBody)
	switch code {
	case http.StatusUnauthorized:
		fmt.Println("access_token 可能已过期（约15分钟），可执行 refresh 换发新 token 后重试")
	case http.StatusRequestEntityTooLarge:
		fmt.Println("请求体超过服务端 1 MiB 上限")
	}
	return nil
}
