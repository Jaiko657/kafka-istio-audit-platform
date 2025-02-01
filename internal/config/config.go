package config

import (
	"os"
	"strconv"
)

type Config struct {
	Env      string
	LogLevel string

	DBHost     string
	DBPort     string
	DBName     string
	DBUser     string
	DBPassword string
	DBSSLMode  string

	KafkaBrokers       string
	KafkaTopicAudit    string
	KafkaTopicDLQ      string
	KafkaConsumerGroup string

	IngestorGRPCAddr     string
	HealthzAddr          string
	RetentionMaxBytes    int64 // when audit_events size exceeds this, drop oldest partitions until below half (default 500MB)
	RetentionCheckSecs   int   // how often to check size (default 600 = 10m)

	HTTPAddr   string
	GRPCAddr   string // query-api gRPC server (inter-service only)
	APIKeyMap  string

	TenantID    string
	ServiceName string
	RatePerSec  int
	Mode        string
}

func Load() Config {
	return Config{
		Env:      str("ENV", "dev"),
		LogLevel: str("LOG_LEVEL", "info"),

		DBHost:     str("DB_HOST", "localhost"),
		DBPort:     str("DB_PORT", "5432"),
		DBName:     str("DB_NAME", "audit"),
		DBUser:     str("DB_USER", "postgres"),
		DBPassword: str("DB_PASSWORD", "postgres"),
		DBSSLMode:  str("DB_SSLMODE", "disable"),

		KafkaBrokers:       str("KAFKA_BROKERS", ""),
		KafkaTopicAudit:    str("KAFKA_TOPIC_AUDIT", "audit.events.v1"),
		KafkaTopicDLQ:      str("KAFKA_TOPIC_DLQ", "audit.events.dlq.v1"),
		KafkaConsumerGroup: str("KAFKA_CONSUMER_GROUP", "audit-ingestor-v1"),

		IngestorGRPCAddr:   str("INGESTOR_GRPC_ADDR", ":9090"),
		HealthzAddr:        str("HEALTHZ_ADDR", ":9091"),
		RetentionMaxBytes:  int64env("RETENTION_MAX_BYTES", 500*1024*1024), // 500MB
		RetentionCheckSecs: integer("RETENTION_CHECK_SECS", 600),           // 10m

		HTTPAddr:  str("HTTP_ADDR", ":8080"),
		GRPCAddr:  str("GRPC_ADDR", ":9092"),
		APIKeyMap: str("API_KEY_MAP", "devkey=tnt_dev"),

		TenantID:    str("TENANT_ID", "tnt_dev"),
		ServiceName: str("SERVICE_NAME", "producer"),
		RatePerSec:  integer("RATE_PER_SEC", 0),
		Mode:        str("MODE", "grpc"),
	}
}

func (c Config) DSN() string {
	return "postgres://" + c.DBUser + ":" + c.DBPassword +
		"@" + c.DBHost + ":" + c.DBPort + "/" + c.DBName +
		"?sslmode=" + c.DBSSLMode
}

func str(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

func integer(k string, d int) int {
	if v := os.Getenv(k); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return d
}

func int64env(k string, d int64) int64 {
	if v := os.Getenv(k); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil {
			return n
		}
	}
	return d
}
