// Package config provides application configuration loading.
package config

import (
	"errors"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds service configuration parameters.
type Config struct {
	HTTPAddr               string
	DatabaseURL            string
	LogLevel               string
	ShutdownTimeout        time.Duration
	DatabaseMaxConns       int32
	DatabaseMinConns       int32
	DatabaseConnectTimeout time.Duration
	DatabaseQueryTimeout   time.Duration
	DatabaseMaxConnLife    time.Duration
	OtelEndpoint           string
	OtelProtocol           string
	OtelTracesSampler      string
	PositionCheckInterval  time.Duration
	PositionStaleAfter     time.Duration
	PositionWorkers        int
	PositionQueueSize      int
	PushHTTPURL            string
	PushRequestTimeout     time.Duration

	GRPCAddr             string
	PushTransport        string
	PushGRPCAddr         string
	BrokerBrokers        []string
	BrokerWriteTimeout   time.Duration
	TripEventsTopic      string
	TripCommandsTopic    string
	TripCommandsDLQTopic string
	ConsumerGroup        string
	ConsumerWorkers      int
}

// Load reads configuration from environment variables.
func Load() (*Config, error) {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		return nil, errors.New("DATABASE_URL is required")
	}
	shutdownTimeout, err := parseDurationEnv("SHUTDOWN_TIMEOUT", 10*time.Second)
	if err != nil {
		return nil, err
	}
	maxConns, err := parseInt32Env("DATABASE_MAX_CONNS", 10)
	if err != nil {
		return nil, err
	}
	minConns, err := parseInt32Env("DATABASE_MIN_CONNS", 2)
	if err != nil {
		return nil, err
	}
	connTimeout, err := parseDurationEnv("DATABASE_CONNECT_TIMEOUT", 5*time.Second)
	if err != nil {
		return nil, err
	}
	queryTimeout, err := parseDurationEnv("DATABASE_QUERY_TIMEOUT", 5*time.Second)
	if err != nil {
		return nil, err
	}
	maxConnLife, err := parseDurationEnv("DATABASE_MAX_CONN_LIFETIME", time.Hour)
	if err != nil {
		return nil, err
	}
	checkInterval, err := parseDurationEnv("POSITION_CHECK_INTERVAL", 30*time.Second)
	if err != nil {
		return nil, err
	}
	staleAfter, err := parseDurationEnv("POSITION_STALE_AFTER", 60*time.Second)
	if err != nil {
		return nil, err
	}
	workers, err := parseIntEnv("POSITION_WORKERS", 4)
	if err != nil {
		return nil, err
	}
	queueSize, err := parseIntEnv("POSITION_QUEUE_SIZE", 100)
	if err != nil {
		return nil, err
	}
	pushTimeout, err := parseDurationEnv("PUSH_REQUEST_TIMEOUT", time.Second)
	if err != nil {
		return nil, err
	}

	pushTransport := getEnv("PUSH_TRANSPORT", "grpc")
	if pushTransport != "grpc" && pushTransport != "http" {
		return nil, errors.New("PUSH_TRANSPORT must be one of: grpc, http")
	}
	pushGRPCAddr := os.Getenv("PUSH_GRPC_ADDR")
	if pushTransport == "grpc" && pushGRPCAddr == "" {
		return nil, errors.New("PUSH_GRPC_ADDR is required when PUSH_TRANSPORT=grpc")
	}
	brokers := splitBrokers(os.Getenv("BROKER_BROKERS"))
	if len(brokers) == 0 {
		return nil, errors.New("BROKER_BROKERS is required")
	}
	brokerWriteTimeout, err := parseDurationEnv("BROKER_WRITE_TIMEOUT", 5*time.Second)
	if err != nil {
		return nil, err
	}
	consumerWorkers, err := parseIntEnv("CONSUMER_WORKERS", 4)
	if err != nil {
		return nil, err
	}

	return &Config{
		HTTPAddr:               getEnv("HTTP_ADDR", ":8080"),
		DatabaseURL:            dbURL,
		LogLevel:               getEnv("LOG_LEVEL", "info"),
		ShutdownTimeout:        shutdownTimeout,
		DatabaseMaxConns:       maxConns,
		DatabaseMinConns:       minConns,
		DatabaseConnectTimeout: connTimeout,
		DatabaseQueryTimeout:   queryTimeout,
		DatabaseMaxConnLife:    maxConnLife,
		OtelEndpoint:           getEnv("OTEL_EXPORTER_OTLP_ENDPOINT", "localhost:4318"),
		OtelProtocol:           getEnv("OTEL_EXPORTER_OTLP_PROTOCOL", "http/protobuf"),
		OtelTracesSampler:      getEnv("OTEL_TRACES_SAMPLER", "always_on"),
		PositionCheckInterval:  checkInterval,
		PositionStaleAfter:     staleAfter,
		PositionWorkers:        workers,
		PositionQueueSize:      queueSize,
		PushHTTPURL:            getEnv("PUSH_HTTP_URL", "http://localhost:8081"),
		PushRequestTimeout:     pushTimeout,
		GRPCAddr:               getEnv("GRPC_ADDR", ":9091"),
		PushTransport:          pushTransport,
		PushGRPCAddr:           pushGRPCAddr,
		BrokerBrokers:          brokers,
		BrokerWriteTimeout:     brokerWriteTimeout,
		TripEventsTopic:        getEnv("TRIP_EVENTS_TOPIC", "trip.events.v1"),
		TripCommandsTopic:      getEnv("TRIP_COMMANDS_TOPIC", "trip.commands.v1"),
		TripCommandsDLQTopic:   getEnv("TRIP_COMMANDS_DLQ_TOPIC", "trip.commands.v1.dlq"),
		ConsumerGroup:          getEnv("CONSUMER_GROUP", "trip-service"),
		ConsumerWorkers:        consumerWorkers,
	}, nil
}

func getEnv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func parseInt32Env(k string, def int32) (int32, error) {
	v := os.Getenv(k)
	if v == "" {
		return def, nil
	}
	n, err := strconv.ParseInt(v, 10, 32)
	if err != nil {
		return 0, err
	}
	return int32(n), nil
}

func parseIntEnv(k string, def int) (int, error) {
	v := os.Getenv(k)
	if v == "" {
		return def, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, err
	}
	if n <= 0 {
		return 0, errors.New(k + " must be positive")
	}
	return n, nil
}

func parseDurationEnv(k string, def time.Duration) (time.Duration, error) {
	v := os.Getenv(k)
	if v == "" {
		return def, nil
	}
	return time.ParseDuration(v)
}

// splitBrokers parses a comma-separated broker list, skipping empty entries.
func splitBrokers(v string) []string {
	if v == "" {
		return nil
	}
	parts := strings.Split(v, ",")
	brokers := make([]string, 0, len(parts))
	for _, p := range parts {
		if b := strings.TrimSpace(p); b != "" {
			brokers = append(brokers, b)
		}
	}
	return brokers
}
