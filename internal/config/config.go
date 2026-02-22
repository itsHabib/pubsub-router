package config

import (
	"os"
	"strconv"
)

type Config struct {
	AdminAddr                string
	AdminDBPath              string
	KafkaBrokers             string
	IngestAddr               string
	DeliveryAddr             string
	AdminServiceURL          string
	ConfigPollIntervalSeconds int
	PProfEnabled             bool
}

func Load() *Config {
	return &Config{
		AdminAddr:                envOrDefault("ADMIN_ADDR", ":8080"),
		AdminDBPath:              envOrDefault("ADMIN_DB_PATH", "data/admin.db"),
		KafkaBrokers:             envOrDefault("KAFKA_BROKERS", "localhost:9092"),
		IngestAddr:               envOrDefault("INGEST_ADDR", ":8081"),
		DeliveryAddr:             envOrDefault("DELIVERY_ADDR", ":8082"),
		AdminServiceURL:          envOrDefault("ADMIN_SERVICE_URL", "http://localhost:8080"),
		ConfigPollIntervalSeconds: envOrDefaultInt("CONFIG_POLL_INTERVAL_SECONDS", 5),
		PProfEnabled:             os.Getenv("PPROF_ENABLED") == "true",
	}
}

func envOrDefault(key, defaultVal string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return defaultVal
}

func envOrDefaultInt(key string, defaultVal int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return defaultVal
}
