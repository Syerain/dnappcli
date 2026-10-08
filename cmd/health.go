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

// healthCmd 对应 GET /api/v1/public/health/db：数据库健康检查。
// 注意：需要认证（位于 public 域，但 public 域整体要求登录）。
var healthCmd = &cobra.Command{
	Use:   "health",
	Short: "数据库健康检查（需登录）",
	Long:  "读取 data.yaml 中的 access_token，调用 GET /api/v1/public/health/db。数据库可连接返回 200 ok；连接失败返回 500。",
	RunE:  runHealth,
}

func init() {
	RootCmd.AddCommand(healthCmd)
}

func runHealth(cmd *cobra.Command, args []string) error {
	td, err := LoadTokenData()
	if err != nil {
		return err
	}

	ctx := context.Background()
	c := client.New(ServerURL())
	code, respBody, err := c.GetJSON(ctx, "/api/v1/public/health/db", td.AccessToken)
	if err != nil {
		return fmt.Errorf("health request failed: %w", err)
	}

	fmt.Printf("HTTP %d\n", code)
	if len(respBody) == 0 {
		return nil
	}
	var resp model.Response
	if jerr := json.Unmarshal(respBody, &resp); jerr == nil {
		fmt.Printf("message: %s\n", resp.Message)
	} else {
		fmt.Printf("body: %s\n", string(respBody))
	}
	if code == http.StatusInternalServerError {
		fmt.Println("数据库连接失败")
	}
	return nil
}
