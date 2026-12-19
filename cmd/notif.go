package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Syerain/dnappcli/internal/model"

	"github.com/spf13/cobra"
)

// notifFlagValues 保存通知命令的 flag 值。
// 每次执行时由 takeNotifFlags 取出并清零，避免 REPL 多次执行时残留上一次的值。
type notifFlagValues struct {
	nid             uint
	nidBegin        uint
	nidEnd          uint
	clientLatestNid uint
	mdTitle         string
	mdContent       string
	titlePreview    string
	emergence       string
	importance      int
	postfix         string
}

var notifFlags notifFlagValues

// takeNotifFlags 取出本次执行的 flag 并重置，供 REPL 复用命令时避免值残留。
func takeNotifFlags() notifFlagValues {
	v := notifFlags
	notifFlags = notifFlagValues{}
	return v
}

// notifCmd 对应 server 的通知子系统：
//   - 读取（需登录，仅返回已发布通知）：/api/v1/public/notif/get/*
//   - 管理（需 admin 角色）：/api/v1/admin/notif/*
var notifCmd = &cobra.Command{
	Use:   "notif",
	Short: "通知读取与管理（single / batch / sync / create / edit / post / withdraw / delete）",
	Long: "调用 server 的通知子系统接口。\n" +
		"读取（需要登录，只返回已发布通知）：single / batch / sync，均以 GET + JSON body 传参。\n" +
		"管理（需要 admin 角色）：create / edit / post / withdraw / delete。\n" +
		"nid 由服务端分配（严格正整数，删除后不回收复用）；未发布草稿与已撤回通知对客户端不可见（404 或从批量结果中省略）。",
}

var notifSingleCmd = &cobra.Command{
	Use:   "single [nid]",
	Short: "按 nid 获取单条已发布通知",
	Long:  "调用 GET /api/v1/public/notif/get/single。需要登录。未发布/已撤回/已删除的 nid 均返回 404（不可区分）。",
	RunE:  runNotifSingle,
}

var notifBatchCmd = &cobra.Command{
	Use:   "batch [nid_begin nid_end]",
	Short: "按闭区间批量获取已发布通知",
	Long:  "调用 GET /api/v1/public/notif/get/batch。需要登录。返回 [nid_begin, nid_end] 内已发布的通知（按 nid 升序）；未发布/已撤回/已删除的 nid 不会出现，结果中可能有空洞。",
	RunE:  runNotifBatch,
}

var notifSyncCmd = &cobra.Command{
	Use:   "sync [client_latest_nid]",
	Short: "增量同步已发布通知（省略参数或 0 表示全量）",
	Long:  "调用 GET /api/v1/public/notif/get/update。需要登录。返回严格大于 client_latest_nid 的已发布通知；上界为服务端最新已发布 nid。客户端已是最新时服务端返回 400（unnecessary business; details::nid already latest）。",
	RunE:  runNotifSync,
}

var notifCreateCmd = &cobra.Command{
	Use:   "create <md_title> <md_content> [title_preview]",
	Short: "创建通知草稿（需 admin）",
	Long: "调用 POST /api/v1/admin/notif/create。需要 admin 角色。\n" +
		"创建出的通知处于未发布状态（post_by / post_at 为 0），对读取接口不可见，需再执行 notif post 才会对客户端可见。\n" +
		"服务端会在响应中返回分配的 nid，可直接用于 notif post <nid>。",
	RunE: runNotifCreate,
}

var notifEditCmd = &cobra.Command{
	Use:   "edit <nid> <md_title> <md_content> [title_preview]",
	Short: "替换通知内容字段（需 admin）",
	Long: "调用 POST /api/v1/admin/notif/update。需要 admin 角色。\n" +
		"替换 md_title / md_content / title_preview / levels；created_at / post_by / post_at 等服务端字段保持不变（已发布通知更新后仍保持发布状态）。",
	RunE: runNotifEdit,
}

var notifPostCmd = &cobra.Command{
	Use:   "post <nid>",
	Short: "发布通知（需 admin）",
	Long:  "调用 POST /api/v1/admin/notif/post。需要 admin 角色。服务端将 post_by 记为操作管理员 uid、post_at 记为当前 unix 秒；发布后通知对已认证用户可见。",
	RunE:  runNotifPost,
}

var notifWithdrawCmd = &cobra.Command{
	Use:   "withdraw <nid>",
	Short: "取消发布通知（需 admin，幂等）",
	Long:  "调用 POST /api/v1/admin/notif/withdraw。需要 admin 角色。清除 post_by / post_at，通知本体保留；撤回后对客户端不可见（已经同步过的客户端不会收到撤回通知）。",
	RunE:  runNotifWithdraw,
}

var notifDeleteCmd = &cobra.Command{
	Use:   "delete <nid>",
	Short: "软删除通知（需 admin，幂等）",
	Long:  "调用 DELETE /api/v1/admin/notif/delete。需要 admin 角色。软删除后该 nid 永久失效且不再复用；对未知 nid 同样返回成功（幂等）。",
	RunE:  runNotifDelete,
}

func init() {
	notifSingleCmd.Flags().UintVar(&notifFlags.nid, "nid", 0, "通知 nid（必填正整数）")

	notifBatchCmd.Flags().UintVar(&notifFlags.nidBegin, "begin", 0, "区间起点 nid（含）")
	notifBatchCmd.Flags().UintVar(&notifFlags.nidEnd, "end", 0, "区间终点 nid（含），需满足 begin < end")

	notifSyncCmd.Flags().UintVar(&notifFlags.clientLatestNid, "latest", 0, "客户端已持有的最新 nid；0 表示全量同步")

	notifCreateCmd.Flags().StringVar(&notifFlags.mdTitle, "md-title", "", "Markdown 标题（md_title）")
	notifCreateCmd.Flags().StringVar(&notifFlags.mdContent, "md-content", "", "Markdown 内容（md_content）")
	notifCreateCmd.Flags().StringVar(&notifFlags.titlePreview, "title-preview", "", "列表预览标题（留空则取 md-title）")
	notifCreateCmd.Flags().StringVar(&notifFlags.emergence, "emergence", "", "紧急级别：A / B / C / D")
	notifCreateCmd.Flags().IntVar(&notifFlags.importance, "importance", 0, "重要度：0-9")
	notifCreateCmd.Flags().StringVar(&notifFlags.postfix, "postfix", "", "级别后缀（可选）")

	notifEditCmd.Flags().UintVar(&notifFlags.nid, "nid", 0, "要替换内容的通知 nid")
	notifEditCmd.Flags().StringVar(&notifFlags.mdTitle, "md-title", "", "新的 Markdown 标题（md_title）")
	notifEditCmd.Flags().StringVar(&notifFlags.mdContent, "md-content", "", "新的 Markdown 内容（md_content）")
	notifEditCmd.Flags().StringVar(&notifFlags.titlePreview, "title-preview", "", "新的列表预览标题（留空则取 md-title）")
	notifEditCmd.Flags().StringVar(&notifFlags.emergence, "emergence", "", "紧急级别：A / B / C / D")
	notifEditCmd.Flags().IntVar(&notifFlags.importance, "importance", 0, "重要度：0-9")
	notifEditCmd.Flags().StringVar(&notifFlags.postfix, "postfix", "", "级别后缀（可选）")

	notifPostCmd.Flags().UintVar(&notifFlags.nid, "nid", 0, "要发布的通知 nid")
	notifWithdrawCmd.Flags().UintVar(&notifFlags.nid, "nid", 0, "要取消发布的通知 nid")
	notifDeleteCmd.Flags().UintVar(&notifFlags.nid, "nid", 0, "要软删除的通知 nid")

	notifCmd.AddCommand(
		notifSingleCmd,
		notifBatchCmd,
		notifSyncCmd,
		notifCreateCmd,
		notifEditCmd,
		notifPostCmd,
		notifWithdrawCmd,
		notifDeleteCmd,
	)
	RootCmd.AddCommand(notifCmd)
}

// parseNotifNid 解析 nid 位置参数（严格正整数）。
func parseNotifNid(s string) (uint, error) {
	v, err := strconv.ParseUint(s, 10, 64)
	if err != nil || v == 0 {
		return 0, fmt.Errorf("nid 必须是正整数，收到 %q", s)
	}
	return uint(v), nil
}

// parseNotifNonNegative 解析非负整数位置参数（client_latest_nid）。
func parseNotifNonNegative(s string) (uint, error) {
	v, err := strconv.ParseUint(s, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("client_latest_nid 必须是非负整数，收到 %q", s)
	}
	return uint(v), nil
}

// notifAuthContext 读取本地 token 并返回 context。
func notifAuthContext() (*model.TokenData, context.Context, error) {
	td, err := LoadTokenData()
	if err != nil {
		return nil, nil, err
	}
	return td, context.Background(), nil
}

// runNotifSingle 对应 GET /api/v1/public/notif/get/single。
func runNotifSingle(cmd *cobra.Command, args []string) error {
	fl := takeNotifFlags()
	nid := fl.nid
	if len(args) >= 1 {
		v, err := parseNotifNid(args[0])
		if err != nil {
			return err
		}
		nid = v
	}
	if nid == 0 {
		return fmt.Errorf("缺少 nid：请用 --nid 指定，或 REPL 下执行 notif single <nid>")
	}

	td, ctx, err := notifAuthContext()
	if err != nil {
		return err
	}
	c := NewClient()
	code, respBody, err := c.GetJSONWithBody(ctx, "/api/v1/public/notif/get/single", td.AccessToken, model.NotifNidBody{Nid: nid})
	if err != nil {
		return fmt.Errorf("notif single request failed: %w", err)
	}

	fmt.Printf("HTTP %d\n", code)
	if code == http.StatusOK {
		var resp model.NotifSingleResponse
		if jerr := json.Unmarshal(respBody, &resp); jerr != nil {
			return fmt.Errorf("parse notif single response: %w", jerr)
		}
		printNotif(resp.Payload)
		return nil
	}
	printErrorResponse(respBody)
	hintNotif(code, false)
	return nil
}

// runNotifBatch 对应 GET /api/v1/public/notif/get/batch。
func runNotifBatch(cmd *cobra.Command, args []string) error {
	fl := takeNotifFlags()
	begin, end := fl.nidBegin, fl.nidEnd
	if len(args) >= 2 {
		b, err := parseNotifNid(args[0])
		if err != nil {
			return err
		}
		e, err := parseNotifNid(args[1])
		if err != nil {
			return err
		}
		begin, end = b, e
	}
	if begin == 0 || end == 0 || begin >= end {
		return fmt.Errorf("区间非法：需满足 0 < nid_begin < nid_end（收到 begin=%d end=%d）", begin, end)
	}

	td, ctx, err := notifAuthContext()
	if err != nil {
		return err
	}
	c := NewClient()
	code, respBody, err := c.GetJSONWithBody(ctx, "/api/v1/public/notif/get/batch", td.AccessToken, model.NotifBatchBody{NidBegin: begin, NidEnd: end})
	if err != nil {
		return fmt.Errorf("notif batch request failed: %w", err)
	}

	fmt.Printf("HTTP %d\n", code)
	if code == http.StatusOK {
		var resp model.NotifBatchResponse
		if jerr := json.Unmarshal(respBody, &resp); jerr != nil {
			return fmt.Errorf("parse notif batch response: %w", jerr)
		}
		printNotifList(resp.Payload)
		return nil
	}
	printErrorResponse(respBody)
	hintNotif(code, false)
	return nil
}

// runNotifSync 对应 GET /api/v1/public/notif/get/update。
func runNotifSync(cmd *cobra.Command, args []string) error {
	fl := takeNotifFlags()
	latest := fl.clientLatestNid
	if len(args) >= 1 {
		v, err := parseNotifNonNegative(args[0])
		if err != nil {
			return err
		}
		latest = v
	}

	td, ctx, err := notifAuthContext()
	if err != nil {
		return err
	}
	c := NewClient()
	code, respBody, err := c.GetJSONWithBody(ctx, "/api/v1/public/notif/get/update", td.AccessToken, model.NotifSyncBody{ClientLatestNid: latest})
	if err != nil {
		return fmt.Errorf("notif sync request failed: %w", err)
	}

	fmt.Printf("HTTP %d\n", code)
	if code == http.StatusOK {
		var resp model.NotifBatchResponse
		if jerr := json.Unmarshal(respBody, &resp); jerr != nil {
			return fmt.Errorf("parse notif sync response: %w", jerr)
		}
		printNotifList(resp.Payload)
		return nil
	}
	printErrorResponse(respBody)
	if code == http.StatusBadRequest && strings.Contains(respMessage(respBody), "already latest") {
		fmt.Println("客户端已是最新：没有比 client_latest_nid 更新的已发布通知")
		return nil
	}
	hintNotif(code, false)
	return nil
}

// runNotifCreate 对应 POST /api/v1/admin/notif/create。
func runNotifCreate(cmd *cobra.Command, args []string) error {
	fl := takeNotifFlags()
	title, content, preview := fl.mdTitle, fl.mdContent, fl.titlePreview
	if len(args) >= 2 {
		title, content = args[0], args[1]
		if len(args) >= 3 {
			preview = args[2]
		}
	}
	if strings.TrimSpace(title) == "" {
		return fmt.Errorf("md_title 不能为空")
	}
	if strings.TrimSpace(content) == "" {
		return fmt.Errorf("md_content 不能为空")
	}
	if preview == "" {
		preview = title
	}
	levels, err := buildNotifLevels(fl)
	if err != nil {
		return err
	}

	td, ctx, err := notifAuthContext()
	if err != nil {
		return err
	}
	c := NewClient()
	body := model.NotifCreateBody{
		Md:           model.NotifMarkdown{Title: title, Content: content},
		TitlePreview: preview,
		Levels:       levels,
	}
	code, respBody, err := c.PostJSON(ctx, "/api/v1/admin/notif/create", td.AccessToken, body)
	if err != nil {
		return fmt.Errorf("notif create request failed: %w", err)
	}

	fmt.Printf("HTTP %d\n", code)
	if code == http.StatusOK {
		var resp model.NotifCreateResponse
		if jerr := json.Unmarshal(respBody, &resp); jerr != nil {
			return fmt.Errorf("parse notif create response: %w", jerr)
		}
		if resp.Nid == 0 {
			return fmt.Errorf("notif create 响应中缺少有效 nid（body: %s）", string(respBody))
		}
		fmt.Printf("通知草稿已创建（未发布）：nid=%d\n", resp.Nid)
		fmt.Printf("发布该通知：notif post %d\n", resp.Nid)
		return nil
	}
	printErrorResponse(respBody)
	hintNotif(code, true)
	return nil
}

// runNotifEdit 对应 POST /api/v1/admin/notif/update。
func runNotifEdit(cmd *cobra.Command, args []string) error {
	fl := takeNotifFlags()
	nid, title, content, preview := fl.nid, fl.mdTitle, fl.mdContent, fl.titlePreview
	if len(args) >= 3 {
		v, err := parseNotifNid(args[0])
		if err != nil {
			return err
		}
		nid, title, content = v, args[1], args[2]
		if len(args) >= 4 {
			preview = args[3]
		}
	}
	if nid == 0 {
		return fmt.Errorf("缺少 nid：请用 --nid 指定，或 REPL 下执行 notif edit <nid> <md_title> <md_content> [title_preview]")
	}
	if strings.TrimSpace(title) == "" {
		return fmt.Errorf("md_title 不能为空")
	}
	if strings.TrimSpace(content) == "" {
		return fmt.Errorf("md_content 不能为空")
	}
	if preview == "" {
		preview = title
	}
	levels, err := buildNotifLevels(fl)
	if err != nil {
		return err
	}

	td, ctx, err := notifAuthContext()
	if err != nil {
		return err
	}
	c := NewClient()
	body := model.NotifUpdateBody{
		Nid:          nid,
		Md:           model.NotifMarkdown{Title: title, Content: content},
		TitlePreview: preview,
		Levels:       levels,
	}
	code, respBody, err := c.PostJSON(ctx, "/api/v1/admin/notif/update", td.AccessToken, body)
	if err != nil {
		return fmt.Errorf("notif edit request failed: %w", err)
	}

	fmt.Printf("HTTP %d\n", code)
	if code == http.StatusOK {
		fmt.Println("通知内容已替换（发布状态保持原样）")
		return nil
	}
	printErrorResponse(respBody)
	hintNotif(code, true)
	return nil
}

// runNotifPost 对应 POST /api/v1/admin/notif/post。
func runNotifPost(cmd *cobra.Command, args []string) error {
	return runNotifSimpleAdminPost(cmd, args, "/api/v1/admin/notif/post", "发布")
}

// runNotifWithdraw 对应 POST /api/v1/admin/notif/withdraw。
func runNotifWithdraw(cmd *cobra.Command, args []string) error {
	return runNotifSimpleAdminPost(cmd, args, "/api/v1/admin/notif/withdraw", "取消发布")
}

// runNotifDelete 对应 DELETE /api/v1/admin/notif/delete（带 JSON body）。
func runNotifDelete(cmd *cobra.Command, args []string) error {
	fl := takeNotifFlags()
	nid := fl.nid
	if len(args) >= 1 {
		v, err := parseNotifNid(args[0])
		if err != nil {
			return err
		}
		nid = v
	}
	if nid == 0 {
		return fmt.Errorf("缺少 nid：请用 --nid 指定，或 REPL 下执行 notif delete <nid>")
	}

	td, ctx, err := notifAuthContext()
	if err != nil {
		return err
	}
	c := NewClient()
	code, respBody, err := c.DoJSON(ctx, http.MethodDelete, "/api/v1/admin/notif/delete", td.AccessToken, model.NotifNidBody{Nid: nid})
	if err != nil {
		return fmt.Errorf("notif delete request failed: %w", err)
	}

	fmt.Printf("HTTP %d\n", code)
	if code == http.StatusOK {
		fmt.Println("通知已软删除（幂等：未知 nid 同样视为成功）")
		return nil
	}
	printErrorResponse(respBody)
	hintNotif(code, true)
	return nil
}

// runNotifSimpleAdminPost 处理形如 POST + {"nid": uint} 的管理端动作（post / withdraw）。
func runNotifSimpleAdminPost(cmd *cobra.Command, args []string, path, action string) error {
	fl := takeNotifFlags()
	nid := fl.nid
	if len(args) >= 1 {
		v, err := parseNotifNid(args[0])
		if err != nil {
			return err
		}
		nid = v
	}
	if nid == 0 {
		return fmt.Errorf("缺少 nid：请用 --nid 指定，或 REPL 下执行 notif %s <nid>", cmd.Name())
	}

	td, ctx, err := notifAuthContext()
	if err != nil {
		return err
	}
	c := NewClient()
	code, respBody, err := c.PostJSON(ctx, path, td.AccessToken, model.NotifNidBody{Nid: nid})
	if err != nil {
		return fmt.Errorf("notif %s request failed: %w", cmd.Name(), err)
	}

	fmt.Printf("HTTP %d\n", code)
	if code == http.StatusOK {
		fmt.Printf("通知已%s：nid=%d\n", action, nid)
		return nil
	}
	printErrorResponse(respBody)
	hintNotif(code, true)
	return nil
}

// buildNotifLevels 校验并构造 levels。
func buildNotifLevels(fl notifFlagValues) (model.NotifLevels, error) {
	em := strings.ToUpper(strings.TrimSpace(fl.emergence))
	switch em {
	case "", "A", "B", "C", "D":
	default:
		return model.NotifLevels{}, fmt.Errorf("emergence 必须为 A / B / C / D，收到 %q", fl.emergence)
	}
	if fl.importance < 0 || fl.importance > 9 {
		return model.NotifLevels{}, fmt.Errorf("importance 必须在 0-9，收到 %d", fl.importance)
	}
	return model.NotifLevels{
		Emergence:  em,
		Importance: fl.importance,
		Postfix:    fl.postfix,
	}, nil
}

// respMessage 提取错误响应外壳中的 message（失败时返回原始体）。
func respMessage(respBody []byte) string {
	var resp model.Response
	if jerr := json.Unmarshal(respBody, &resp); jerr == nil {
		return resp.Message
	}
	return string(respBody)
}

func printNotif(n model.NotificationDTO) {
	fmt.Printf("nid:           %d\n", n.Nid)
	fmt.Printf("title_preview: %s\n", n.TitlePreview)
	fmt.Printf("md_title:      %s\n", n.MdTitle)
	fmt.Printf("md_content:    %s\n", n.MdContent)
	fmt.Printf("post_by:       %d\n", n.PostBy)
	if n.PostAt != 0 {
		fmt.Printf("post_at:       %d (%s)\n", n.PostAt, time.Unix(int64(n.PostAt), 0).Format("2006-01-02 15:04:05"))
	} else {
		fmt.Println("post_at:       0")
	}
	fmt.Printf("levels:        emergence=%s importance=%d postfix=%s\n",
		n.Levels.Emergence, n.Levels.Importance, n.Levels.Postfix)
}

func printNotifList(list []model.NotificationDTO) {
	if len(list) == 0 {
		fmt.Println("payload: （空）")
		return
	}
	for i, n := range list {
		if i > 0 {
			fmt.Println("---")
		}
		printNotif(n)
	}
}

// hintNotif 打印通知接口常见错误的处理提示。
func hintNotif(code int, admin bool) {
	switch code {
	case http.StatusUnauthorized:
		fmt.Println("access_token 可能已过期（约15分钟），可执行 refresh 换发新 token 后重试")
	case http.StatusForbidden:
		if admin {
			fmt.Println("需要 admin 角色（当前账号权限不足）")
		} else {
			fmt.Println("资源不可访问（403）")
		}
	case http.StatusNotFound:
		fmt.Println("通知不存在，或尚未发布/已撤回/已删除（对外均表现为 404）")
	case http.StatusRequestEntityTooLarge:
		fmt.Println("请求体超过服务端 1 MiB 上限")
	}
}
