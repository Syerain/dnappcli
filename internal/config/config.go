package config

// Config 是 dnappcli 的配置文件结构。
// 注意：server 端配置与客户端配置即便字段同名也各自独立。
type Config struct {
	Main struct {
		IsDebugMode bool `mapstructure:"isDebugMode" default:"false"`
	} `mapstructure:"main"`

	Log struct {
		IsColored bool `mapstructure:"isColored" default:"false"`
	} `mapstructure:"log"`

	Http struct {
		// InsecureSkipVerify 跳过 HTTPS 证书校验（server 开启自签证书 TLS 调试时使用）；
		// 等价于命令行全局参数 --insecure。
		InsecureSkipVerify bool `mapstructure:"insecureSkipVerify" default:"false"`
	} `mapstructure:"http"`

	Security struct {
		// RegistercodeEnckey 是签发注册码所用的 ed25519 私钥（十六进制）。
		RegistercodeEnckey string `mapstructure:"registercodeEnckey"`
	} `mapstructure:"security"`
}
