package model

// RegisterBody 与 server internal/model.RegisterBody 契约一致，
// 用于构造 /api/v1/register 的请求体。
// 注意：server 的 model 位于 internal/ 下无法被外部模块引用，
// 因此在此按 api.v1.md 复刻一份；JSON 字段名须与文档保持一致。
type RegisterBody struct {
	Registerway  string `json:"registerway"`
	Username     string `json:"username"`
	Nickname     string `json:"nickname"`
	Password     string `json:"password"`
	Registercode string `json:"registercode"`
}

// Response 描述 server 统一的响应外壳。
// 当前 server 返回 {"message": "..."}。
type Response struct {
	Message string `json:"message"`
}

// LoginBody 与 server internal/model.LoginBody 契约一致，
// 用于构造 /api/v1/login 的请求体。
// entrycode 为预留字段：legacy 方式不使用，留空即可。
type LoginBody struct {
	Loginway  string `json:"loginway"`
	Username  string `json:"username"`
	Password  string `json:"password"`
	Entrycode string `json:"entrycode,omitempty"`
}

// LoginResponse 对应 /api/v1/login 与 /api/v1/refresh-access-token
// 成功时的返回体（两者形状一致，直接复用）。
type LoginResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
}

// TokenData 对应保存在 data.yaml 中的会话信息。
// username 由 login 写入：/user/{username}/info 与 calendar 系列接口的
// 路径段需要它（旧版 data.yaml 无此字段，重新 login 即可补上）。
type TokenData struct {
	Username     string `yaml:"username,omitempty"`
	AccessToken  string `yaml:"access_token"`
	RefreshToken string `yaml:"refresh_token"`
}

// InfoMe 对应 server GET /api/v1/user/{username}/info 成功时返回的用户信息体。
// server 的 InfoMeResponse 内嵌 model.InfoUser，JSON 序列化会平铺展开，
// 因此这里以扁平结构对齐（RegisterTime 对应 server 的 time.Time -> JSON 字符串）。
// github_id / github_login 在 server 端可空（null），故用指针接收。
type InfoMe struct {
	Uid          uint    `json:"uid"`
	Username     string  `json:"username"`
	Nickname     string  `json:"nickname"`
	Email        string  `json:"email"`
	RegisterTime string  `json:"register_time"`
	Role         string  `json:"role"`
	GitHubID     *int64  `json:"github_id"`
	GitHubLogin  *string `json:"github_login"`
}

// MeResponse 对应 GET /api/v1/user/{username}/info 的响应体。
type MeResponse struct {
	InfoMe
}

// RefreshAccessTokenBody 与 server 的 refresh-access-token 请求体契约一致，
// 用于构造 /api/v1/refresh-access-token 的请求体。
// 响应体形状与 LoginResponse 相同（access_token + refresh_token），直接复用。
type RefreshAccessTokenBody struct {
	RefreshToken string `json:"refresh_token"`
}

// SignoutBody 与 server internal/model.SignoutBody 的请求字段契约一致，
// 用于构造 /api/v1/user/signout 的请求体：
//   - refresh_token 指称"本会话"（必填；吊销后立即无法再刷新）
//   - session 为预留字段，当前必须省略或为空数组，非空会被 server 拒绝（400）
//   - uid 永远由 server 从 JWT claims 注入，绝不由请求体携带

type SignoutBody struct {
	RefreshToken string   `json:"refresh_token"`
	Session      []string `json:"session,omitempty"`
}

// CalendarItemBody 与 server internal/model.CalendarItemBody 契约一致，
// 用于构造 PUT /api/v1/user/{username}/calendar 的请求体。
// weekday 为 0-6（0=周日）；start_min/end_min 为距当天 00:00 的分钟数，
// server 强制 0 <= start_min < end_min <= 1440，title 非空（1-255 字符）。
// roaming 为预留描述字段：不传时 server 端取零值，当前无实际作用。
type CalendarItemBody struct {
	Weekday  int    `json:"weekday"`
	StartMin int    `json:"start_min"`
	EndMin   int    `json:"end_min"`
	Title    string `json:"title"`
}

// CalendarPutBody 对应 PUT /api/v1/user/{username}/calendar 的请求体：
// records 为全量课表（可为空数组表示清空，上限 200 条）。
// uid 由 server 从 JWT claims 注入，绝不由请求体携带。
type CalendarPutBody struct {
	Records []CalendarItemBody `json:"records"`
}

// Roaming 与 server model.Roaming 契约一致：预留的描述性字段，当前恒为空字符串。
// 私有域课表响应（整体与单条 records 内均）携带，公共域响应被剥离。
type Roaming struct {
	Description string `json:"description"`
	Annotation  string `json:"annotation"`
}

// CalendarItem 对应 server 私有域课表响应中的单条课程条目
// （GET /api/v1/user/{username}/calendar）。
type CalendarItem struct {
	Roaming    Roaming `json:"roaming"`
	CalendarID uint    `json:"calendar_id"`
	Weekday    int     `json:"weekday"`
	StartMin   int     `json:"start_min"`
	EndMin     int     `json:"end_min"`
	Title      string  `json:"title"`
}

// CalendarGetResponse 对应 GET /api/v1/user/{username}/calendar 的响应体。
// records 按 weekday、start_min 升序；课表存在但无条目时为 []。
type CalendarGetResponse struct {
	Roaming    Roaming        `json:"roaming"`
	Uid        uint           `json:"uid"`
	CalendarID uint           `json:"calendar_id"`
	Records    []CalendarItem `json:"records"`
}

// PublicCalendarItem 对应公共域课表响应中的单条课程条目
// （GET /api/v1/public/user/{username}/calendar，无 roaming 字段）。
type PublicCalendarItem struct {
	CalendarID uint   `json:"calendar_id"`
	Weekday    int    `json:"weekday"`
	StartMin   int    `json:"start_min"`
	EndMin     int    `json:"end_min"`
	Title      string `json:"title"`
}

// PublicCalendarGetResponse 对应 GET /api/v1/public/user/{username}/calendar
// 的响应体（无 roaming，其余与私有域一致）。
type PublicCalendarGetResponse struct {
	Uid        uint                 `json:"uid"`
	CalendarID uint                 `json:"calendar_id"`
	Records    []PublicCalendarItem `json:"records"`
}

// PublicInfoGetResponse 对应 GET /api/v1/public/user/{username}/info 的
// 脱敏资料响应体：不含 email、github_id、github_login。
type PublicInfoGetResponse struct {
	Uid          uint   `json:"uid"`
	Username     string `json:"username"`
	Nickname     string `json:"nickname"`
	RegisterTime string `json:"register_time"`
	Role         string `json:"role"`
}
