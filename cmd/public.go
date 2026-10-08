package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/Syerain/dnappcli/internal/client"
	"github.com/Syerain/dnappcli/internal/model"

	"github.com/spf13/cobra"
)

// publicCmd 对应 /api/v1/public/... 下的公共只读域端点：
// 需要认证（Bearer access_token），但不做属主校验，可查看任意用户。
var publicCmd = &cobra.Command{
	Use:   "public",
	Short: "公共只读域（info / calendar，可查看任意用户）",
	Long:  "调用 /api/v1/public/user/{username}/... 系列接口。需要登录，但不做属主校验：任何已认证用户可查看任意用户的脱敏资料与课表。",
}

var publicInfoCmd = &cobra.Command{
	Use:   "info <username>",
	Short: "查看任意用户的脱敏资料",
	Long:  "调用 GET /api/v1/public/user/{username}/info。脱敏视图：不含 email、github_id、github_login。需要登录。",
	Args:  cobra.ExactArgs(1),
	RunE:  runPublicInfo,
}

var publicCalendarCmd = &cobra.Command{
	Use:   "calendar <username>",
	Short: "查看任意用户的课表",
	Long:  "调用 GET /api/v1/public/user/{username}/calendar。与私有域课表一致但剥离 roaming 描述字段。需要登录。",
	Args:  cobra.ExactArgs(1),
	RunE:  runPublicCalendar,
}

func init() {
	publicCmd.AddCommand(publicInfoCmd, publicCalendarCmd)
	RootCmd.AddCommand(publicCmd)
}

func runPublicInfo(cmd *cobra.Command, args []string) error {
	td, err := LoadTokenData()
	if err != nil {
		return err
	}

	ctx := context.Background()
	c := client.New(ServerURL())
	path := "/api/v1/public/user/" + url.PathEscape(args[0]) + "/info"
	code, respBody, err := c.GetJSON(ctx, path, td.AccessToken)
	if err != nil {
		return fmt.Errorf("public info request failed: %w", err)
	}

	fmt.Printf("HTTP %d\n", code)
	if code == http.StatusOK {
		var info model.PublicInfoGetResponse
		if jerr := json.Unmarshal(respBody, &info); jerr != nil {
			return fmt.Errorf("parse public info response: %w", jerr)
		}
		printPublicInfo(&info)
		return nil
	}
	printErrorResponse(respBody)
	if code == http.StatusUnauthorized {
		fmt.Println("access_token 可能已过期（约15分钟），可执行 refresh 换发新 token 后重试")
	}
	if code == http.StatusNotFound {
		fmt.Println("用户不存在")
	}
	return nil
}

func runPublicCalendar(cmd *cobra.Command, args []string) error {
	td, err := LoadTokenData()
	if err != nil {
		return err
	}

	ctx := context.Background()
	c := client.New(ServerURL())
	path := "/api/v1/public/user/" + url.PathEscape(args[0]) + "/calendar"
	code, respBody, err := c.GetJSON(ctx, path, td.AccessToken)
	if err != nil {
		return fmt.Errorf("public calendar request failed: %w", err)
	}

	fmt.Printf("HTTP %d\n", code)
	if code == http.StatusOK {
		var cal model.PublicCalendarGetResponse
		if jerr := json.Unmarshal(respBody, &cal); jerr != nil {
			return fmt.Errorf("parse public calendar response: %w", jerr)
		}
		printPublicCalendar(&cal)
		return nil
	}
	printErrorResponse(respBody)
	switch code {
	case http.StatusUnauthorized:
		fmt.Println("access_token 可能已过期（约15分钟），可执行 refresh 换发新 token 后重试")
	case http.StatusNotFound:
		fmt.Println("用户不存在，或该用户尚未创建课表")
	}
	return nil
}

func printPublicInfo(info *model.PublicInfoGetResponse) {
	fmt.Printf("uid:           %d\n", info.Uid)
	fmt.Printf("username:      %s\n", info.Username)
	fmt.Printf("nickname:      %s\n", info.Nickname)
	fmt.Printf("register_time: %s\n", info.RegisterTime)
	fmt.Printf("role:          %s\n", info.Role)
}

func printPublicCalendar(cal *model.PublicCalendarGetResponse) {
	fmt.Printf("uid:         %d\n", cal.Uid)
	fmt.Printf("calendar_id: %d\n", cal.CalendarID)
	if len(cal.Records) == 0 {
		fmt.Println("records:     （空）")
		return
	}
	fmt.Println("records:")
	for _, it := range cal.Records {
		fmt.Printf("  %-9s %02d:%02d-%02d:%02d  %s\n",
			time.Weekday(it.Weekday).String(),
			it.StartMin/60, it.StartMin%60,
			it.EndMin/60, it.EndMin%60,
			it.Title,
		)
	}
}
