package config

import (
	"os"
	"strconv"

	"github.com/joho/godotenv"
	"go.uber.org/fx"
)

type EnvSnapshot struct {
	IsProd                   bool
	AccessControlAllowOrigin string
}

type Config struct {
	AppEnv                   string
	IsProd                   bool
	AppPort                  string
	GRPCPort                 string
	AccessControlAllowOrigin string

	DBHost     string
	DBPort     string
	DBUser     string
	DBPassword string
	DBName     string
	DBSSLMode  string

	S3Endpoint     string
	S3Region       string
	S3AccessKey    string
	S3SecretKey    string
	S3Bucket       string
	S3UsePathStyle bool
}

func NewConfig() *Config {
	_ = godotenv.Load("../../env/api-image.env")

	isProd, _ := strconv.ParseBool(getEnv("IS_PROD", "false"))
	usePathStyle, _ := strconv.ParseBool(getEnv("S3_USE_PATH_STYLE", "true"))

	return &Config{
		AppEnv:                   getEnv("APP_ENV", "development"),
		IsProd:                   isProd,
		AppPort:                  getEnv("APP_PORT", "8082"),
		GRPCPort:                 getEnv("GRPC_PORT", "50052"),
		AccessControlAllowOrigin: getEnv("ACCESS_CONTROL_ALLOW_ORIGIN", "http://localhost:4200"),

		DBHost:     getEnv("DB_HOST", "raqimetry-postgres"),
		DBPort:     getEnv("DB_PORT", "5432"),
		DBUser:     getEnv("DB_USER", "postgres"),
		DBPassword: getEnv("DB_PASSWORD", "postgres"),
		DBName:     getEnv("DB_NAME", "raqimetry"),
		DBSSLMode:  getEnv("DB_SSLMODE", "disable"),

		S3Endpoint:     getEnv("S3_ENDPOINT", "http://raqimetry-versitygw:7070"),
		S3Region:       getEnv("S3_REGION", "us-east-1"),
		S3AccessKey:    getEnv("S3_ACCESS_KEY", "raqimetry_admin"),
		S3SecretKey:    getEnv("S3_SECRET_KEY", "raqimetry_secret_key_change_me"),
		S3Bucket:       getEnv("S3_BUCKET", "raqimetry-media"),
		S3UsePathStyle: usePathStyle,
	}
}

func (c *Config) Snapshot() EnvSnapshot {
	return EnvSnapshot{
		IsProd:                   c.IsProd,
		AccessControlAllowOrigin: c.AccessControlAllowOrigin,
	}
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

var Module = fx.Module("config", fx.Provide(NewConfig))