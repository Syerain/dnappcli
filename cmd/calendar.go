package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Syerain/dnappcli/internal/client"
	"github.com/Syerain/dnappcli/internal/model"

	"github.com/spf13/cobra"
)

// maxCalendarRecords 与 server 的校验上限保持一致。
const maxCalendarRecords = 200

var calendarFlags struct {
	username string
	slots    []string
	clear    bool
}

// calendarCmd 对应 /api/v1/user/{username}/calendar 系列接口。
var calendarCmd = &cobra.Command{
	Use:   "calendar",
	Short: "课表管理（get / put / delete）",
	Long:  "调用 server 的 /api/v1/user/{username}/calendar 系列接口。username 优先取 --username，否则读 data.yaml 中 login 保存的用户名。",
}

var calendarGetCmd = &cobra.Command{
	Use:   "get",
	Short: "获取当前用户的课表",
	Long:  "读取课表（含全部课程条目，按 weekday、start_min 升序）。尚未创建课表时 server 返回 404。",
	RunE:  runCalendarGet,
}

var calendarPutCmd = &cobra.Command{
	Use:   "put",
	Short: "全量替换当前用户的课表（首次调用即创建）",
	Long: "全量替换课表，语义幂等。每个课程条目用 --slot 传入，格式：weekday:startMin:endMin:title\n" +
		"例如：calendar put --slot \"1:480:570:数学\" --slot \"2:960:1050:英语\"\n" +
		"weekday 为 0-6（0=周日）；startMin/endMin 为距当天 00:00 的分钟数（0 <= start < end <= 1440）；title 非空（1-255 字符）。\n" +
		"--clear 表示清空课表（records 传空数组）。--slot 与 --clear 二选一。",
	RunE: runCalendarPut,
}

var calendarDeleteCmd = &cobra.Command{
	Use:   "delete",
	Short: "删除当前用户的课表（幂等）",
	Long:  "删除课表连同全部课程条目。接口幂等，课表不存在同样返回 200。",
	RunE:  runCalendarDelete,
}

func init() {
	calendarCmd.PersistentFlags().StringVar(&calendarFlags.username, "username", "", "用户名（默认读 data.yaml 中保存的 username）")
	calendarPutCmd.Flags().StringArrayVar(&calendarFlags.slots, "slot", nil, "课程条目 weekday:startMin:endMin:title，可重复")
	calendarPutCmd.Flags().BoolVar(&calendarFlags.clear, "clear", false, "清空课表（records 传空数组）")

	calendarCmd.AddCommand(calendarGetCmd, calendarPutCmd, calendarDeleteCmd)
	RootCmd.AddCommand(calendarCmd)
}

// calendarPath 构造 /api/v1/user/{username}/calendar。
func calendarPath(username string) string {
	return "/api/v1/user/" + url.PathEscape(username) + "/calendar"
}

// resolveCalendarUser 读取 token 并解析出本次请求使用的 username。
func resolveCalendarUser() (td *model.TokenData, path string, err error) {
	td, err = LoadTokenData()
	if err != nil {
		return nil, "", err
	}
	username, err := ResolveUsername(calendarFlags.username, td)
	if err != nil {
		return nil, "", err
	}
	return td, calendarPath(username), nil
}

func runCalendarGet(cmd *cobra.Command, args []string) error {
	td, path, err := resolveCalendarUser()
	if err != nil {
		return err
	}

	ctx := context.Background()
	c := client.New(ServerURL())
	code, respBody, err := c.GetJSON(ctx, path, td.AccessToken)
	if err != nil {
		return fmt.Errorf("calendar get request failed: %w", err)
	}

	fmt.Printf("HTTP %d\n", code)
	if code == http.StatusOK {
		var cal model.CalendarGetResponse
		if jerr := json.Unmarshal(respBody, &cal); jerr != nil {
			return fmt.Errorf("parse calendar response: %w", jerr)
		}
		printCalendar(&cal)
		return nil
	}
	printErrorResponse(respBody)
	hintCalendar(code)
	return nil
}

func runCalendarPut(cmd *cobra.Command, args []string) error {
	td, path, err := resolveCalendarUser()
	if err != nil {
		return err
	}

	var records []model.CalendarItemBody
	switch {
	case calendarFlags.clear && len(calendarFlags.slots) > 0:
		return fmt.Errorf("--clear 与 --slot 不能同时使用")
	case calendarFlags.clear:
		records = []model.CalendarItemBody{}
	case len(calendarFlags.slots) > 0:
		for _, s := range calendarFlags.slots {
			it, perr := parseCalendarSlot(s)
			if perr != nil {
				return perr
			}
			records = append(records, it)
		}
	default:
		return fmt.Errorf("请用 --slot 提供课程条目，或用 --clear 清空课表")
	}
	if len(records) > maxCalendarRecords {
		return fmt.Errorf("课程条目过多（%d > %d）", len(records), maxCalendarRecords)
	}

	body := model.CalendarPutBody{Records: records}

	ctx := context.Background()
	c := client.New(ServerURL())
	code, respBody, err := c.PutJSON(ctx, path, td.AccessToken, body)
	if err != nil {
		return fmt.Errorf("calendar put request failed: %w", err)
	}

	fmt.Printf("HTTP %d\n", code)
	if code == http.StatusOK {
		fmt.Println("课表已更新")
		return nil
	}
	printErrorResponse(respBody)
	hintCalendar(code)
	return nil
}

func runCalendarDelete(cmd *cobra.Command, args []string) error {
	td, path, err := resolveCalendarUser()
	if err != nil {
		return err
	}

	ctx := context.Background()
	c := client.New(ServerURL())
	code, respBody, err := c.DeleteJSON(ctx, path, td.AccessToken)
	if err != nil {
		return fmt.Errorf("calendar delete request failed: %w", err)
	}

	fmt.Printf("HTTP %d\n", code)
	if code == http.StatusOK {
		fmt.Println("课表已删除（幂等：原本不存在也视为成功）")
		return nil
	}
	printErrorResponse(respBody)
	hintCalendar(code)
	return nil
}

// parseCalendarSlot 解析 "weekday:startMin:endMin:title"，
// 并在客户端预校验 server 端的约束，尽早给出可读错误。
func parseCalendarSlot(s string) (model.CalendarItemBody, error) {
	parts := strings.SplitN(s, ":", 4)
	if len(parts) != 4 {
		return model.CalendarItemBody{}, fmt.Errorf("slot 格式应为 weekday:startMin:endMin:title，收到 %q", s)
	}

	weekday, err := strconv.Atoi(parts[0])
	if err != nil {
		return model.CalendarItemBody{}, fmt.Errorf("weekday 必须是整数，收到 %q", parts[0])
	}
	startMin, err := strconv.Atoi(parts[1])
	if err != nil {
		return model.CalendarItemBody{}, fmt.Errorf("startMin 必须是整数，收到 %q", parts[1])
	}
	endMin, err := strconv.Atoi(parts[2])
	if err != nil {
		return model.CalendarItemBody{}, fmt.Errorf("endMin 必须是整数，收到 %q", parts[2])
	}
	title := parts[3]

	it := model.CalendarItemBody{Weekday: weekday, StartMin: startMin, EndMin: endMin, Title: title}
	if it.Weekday < 0 || it.Weekday > 6 {
		return model.CalendarItemBody{}, fmt.Errorf("weekday 必须在 0-6（0=周日），收到 %d", it.Weekday)
	}
	if it.StartMin < 0 || it.EndMin > 24*60 || it.StartMin >= it.EndMin {
		return model.CalendarItemBody{}, fmt.Errorf("时间必须满足 0 <= startMin < endMin <= 1440，收到 %d:%d", it.StartMin, it.EndMin)
	}
	if strings.TrimSpace(it.Title) == "" {
		return model.CalendarItemBody{}, fmt.Errorf("title 不能为空")
	}
	if utf8.RuneCountInString(it.Title) > 255 {
		return model.CalendarItemBody{}, fmt.Errorf("title 过长（>255 字符）")
	}
	return it, nil
}

// printCalendar 以人类可读格式输出课表（私有域响应，含 uid 与预留的 roaming 描述字段）。
func printCalendar(cal *model.CalendarGetResponse) {
	fmt.Printf("uid:         %d\n", cal.Uid)
	fmt.Printf("calendar_id: %d\n", cal.CalendarID)
	fmt.Printf("roaming:     description=%q annotation=%q（预留字段，当前恒为空）\n",
		cal.Roaming.Description, cal.Roaming.Annotation)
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

// printErrorResponse 按统一错误外壳打印非 200 响应。
func printErrorResponse(respBody []byte) {
	var resp model.Response
	if jerr := json.Unmarshal(respBody, &resp); jerr == nil {
		fmt.Printf("message: %s\n", resp.Message)
	} else {
		fmt.Printf("body: %s\n", string(respBody))
	}
}

// hintCalendar 打印常见错误的处理提示。
func hintCalendar(code int) {
	switch code {
	case http.StatusUnauthorized:
		fmt.Println("access_token 可能已过期（约15分钟），可执行 refresh 换发新 token 后重试")
	case http.StatusForbidden:
		fmt.Println("路径中的 username 与认证身份不一致，可执行 login 后重试")
	case http.StatusNotFound:
		fmt.Println("尚未创建课表，可执行 calendar put 创建")
	case http.StatusRequestEntityTooLarge:
		fmt.Println("请求体超过服务端 1 MiB 上限")
	}
}
