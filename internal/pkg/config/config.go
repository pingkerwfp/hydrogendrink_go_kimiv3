// Package config 负责从 YAML 配置文件加载应用所需的全量配置项, 提供全局访问入口。
package config

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

// Config 应用全局配置聚合, 对应 YAML 顶层结构
type Config struct {
	App    AppConfig    `yaml:"app"`
	MySQL  MySQLConfig  `yaml:"mysql"`
	Redis  RedisConfig  `yaml:"redis"`
	JWT    JWTConfig    `yaml:"jwt"`
	MQTT   MQTTConfig   `yaml:"mqtt"`
	Wechat WechatConfig `yaml:"wechat"`
	SMS    SMSConfig    `yaml:"sms"`
	Log    LogConfig    `yaml:"log"`
}

// AppConfig 应用基础配置(名称/环境/端口)
type AppConfig struct {
	Name string `yaml:"name"`
	Env  string `yaml:"env"`
	Port int    `yaml:"port"`
}

// MySQLConfig MySQL 数据库连接与连接池参数
type MySQLConfig struct {
	Host     string `yaml:"host"`
	Port     int    `yaml:"port"`
	User     string `yaml:"user"`
	Password string `yaml:"password"`
	DB       string `yaml:"db"`
	MaxOpen  int    `yaml:"max_open"`
	MaxIdle  int    `yaml:"max_idle"`
}

// DSN 拼装 MySQL DSN, 强制 utf8mb4 + 本地时区(+08:00) + parseTime, 避免时间解析偏差
func (m MySQLConfig) DSN() string {
	return fmt.Sprintf("%s:%s@tcp(%s:%d)/%s?charset=utf8mb4&parseTime=True&loc=Local&time_zone=%%27%%2B08%%3A00%%27",
		m.User, m.Password, m.Host, m.Port, m.DB)
}

// RedisConfig Redis 连接参数
type RedisConfig struct {
	Addr     string `yaml:"addr"`
	Password string `yaml:"password"`
	DB       int    `yaml:"db"`
}

// JWTConfig JWT 签发参数(密钥/Access 与 Refresh TTL/签发方)
type JWTConfig struct {
	Secret     string `yaml:"secret"`
	AccessTTL  int    `yaml:"access_ttl"`
	RefreshTTL int    `yaml:"refresh_ttl"`
	Issuer     string `yaml:"issuer"`
}

// MQTTConfig MQTT Broker 连接参数
type MQTTConfig struct {
	Broker   string `yaml:"broker"`
	User     string `yaml:"user"`
	Password string `yaml:"password"`
	ClientID string `yaml:"client_id"`
}

// WechatConfig 微信小程序 + 商户支付配置(含支付/退款回调地址)
type WechatConfig struct {
	Appid           string `yaml:"appid"`
	Secret          string `yaml:"secret"`
	MchID           string `yaml:"mch_id"`
	MchKey          string `yaml:"mch_key"`
	NotifyURL       string `yaml:"notify_url"`
	RefundNotifyURL string `yaml:"refund_notify_url"`
}

// LogConfig 日志配置(级别与目录)
type LogConfig struct {
	Level string `yaml:"level"`
	Dir   string `yaml:"dir"`
}

// SMSConfig 短信验证码配置(provider=mock 时使用后门码, 不发真实短信)
type SMSConfig struct {
	Provider     string `yaml:"provider"`      // mock | aliyun | tencent
	CodeTTL      int    `yaml:"code_ttl"`      // 验证码有效期(秒), 默认 300
	SendInterval int    `yaml:"send_interval"` // 发送间隔(秒), 默认 60
	MockCode     string `yaml:"mock_code"`     // 后门码, 默认 888888
}

// cfg 进程内全局配置单例, 由 Load 初始化
var cfg *Config

// Load 读取并解析 YAML 配置文件, 同时缓存到全局单例
func Load(path string) (*Config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}
	var c Config
	if err := yaml.Unmarshal(b, &c); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}
	cfg = &c
	return cfg, nil
}

// Get 返回全局配置单例, 调用前需确保 Load 已执行
func Get() *Config { return cfg }
