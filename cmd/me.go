package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"

	"github.com/Syerain/dnappcli/internal/client"
	"github.com/Syerain/dnappcli/internal/model"

	"github.com/spf13/cobra"
)

var meFlags struct {
	username string
}

var meCmd = &cobra.Command{
	Use:   "me",
	Short: "获取当前登录用户信息",
	Long:  "读取 data.yaml 中的 access_token，调用 GET /api/v1/user/{username}/info 获取当前用户信息。username 优先取 --username，否则读 data.yaml 中 login 保存的用户名。",
	RunE:  runMe,
}

func init() {
	meCmd.Flags().StringVar(&meFlags.username, "username", "", "用户名（默认读 data.yaml 中保存的 username）")
	RootCmd.AddCommand(meCmd)
}

func runMe(cmd *cobra.Command, args []string) error {
	td, err := LoadTokenData()
	if err != nil {
		return err
	}
	username, err := ResolveUsername(meFlags.username, td)
	if err != nil {
		return err
	}

	ctx := context.Background()
	c := client.New(ServerURL())
	path := "/api/v1/user/" + url.PathEscape(username) + "/info"
	code, respBody, err := c.GetJSON(ctx, path, td.AccessToken)
	if err != nil {
		return fmt.Errorf("me request failed: %w", err)
	}

	fmt.Printf("HTTP %d\n", code)
	if code == http.StatusOK {
		var me model.MeResponse
		if jerr := json.Unmarshal(respBody, &me); jerr != nil {
			return fmt.Errorf("parse me response: %w", jerr)
		}
		printInfoMe(me.InfoMe)
		return nil
	}

	// 非 200：按统一错误外壳打印
	printErrorResponse(respBody)
	if code == http.StatusUnauthorized {
		fmt.Println("access_token 可能已过期（约15分钟），可执行 refresh 换发新 token 后重试")
	}
	if code == http.StatusForbidden {
		fmt.Println("路径中的 username 与认证身份不一致，可执行 login 后重试")
	}
	if code == http.StatusNotFound {
		fmt.Println("用户不存在（可能已被删除）")
	}
	return nil
}

func printInfoMe(m model.InfoMe) {
	fmt.Printf("uid:           %d\n", m.Uid)
	fmt.Printf("username:      %s\n", m.Username)
	fmt.Printf("nickname:      %s\n", m.Nickname)
	fmt.Printf("email:         %s\n", m.Email)
	fmt.Printf("register_time: %s\n", m.RegisterTime)
	fmt.Printf("role:          %s\n", m.Role)
	if m.GitHubID != nil {
		fmt.Printf("github_id:     %d\n", *m.GitHubID)
	} else {
		fmt.Println("github_id:     -")
	}
	if m.GitHubLogin != nil {
		fmt.Printf("github_login:  %s\n", *m.GitHubLogin)
	} else {
		fmt.Println("github_login:  -")
	}
}
