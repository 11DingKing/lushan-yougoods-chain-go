package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Addr                 string
	DatabasePath         string
	SessionTTL           time.Duration
	WorkerPollInterval   time.Duration
	WorkerAttemptTimeout time.Duration
	WorkerMaxAttempts    int
	ShutdownTimeout      time.Duration
	BootstrapEmail       string
	BootstrapPassword    string
}

func Load() (Config, error) {
	cfg := Config{
		Addr:                 value("APP_ADDR", ":8080"),
		DatabasePath:         value("APP_DATABASE_PATH", "./data/yougoods.db"),
		BootstrapEmail:       strings.ToLower(strings.TrimSpace(value("APP_BOOTSTRAP_EMAIL", "inspector@example.test"))),
		BootstrapPassword:    value("APP_BOOTSTRAP_PASSWORD", "change-this-before-production"),
		SessionTTL:           12 * time.Hour,
		WorkerPollInterval:   2 * time.Second,
		WorkerAttemptTimeout: 10 * time.Second,
		WorkerMaxAttempts:    5,
		ShutdownTimeout:      10 * time.Second,
	}

	var err error
	if cfg.SessionTTL, err = duration("APP_SESSION_TTL", cfg.SessionTTL); err != nil {
		return Config{}, err
	}
	if cfg.WorkerPollInterval, err = duration("APP_WORKER_POLL_INTERVAL", cfg.WorkerPollInterval); err != nil {
		return Config{}, err
	}
	if cfg.WorkerAttemptTimeout, err = duration("APP_WORKER_ATTEMPT_TIMEOUT", cfg.WorkerAttemptTimeout); err != nil {
		return Config{}, err
	}
	if cfg.ShutdownTimeout, err = duration("APP_SHUTDOWN_TIMEOUT", cfg.ShutdownTimeout); err != nil {
		return Config{}, err
	}
	if cfg.WorkerMaxAttempts, err = integer("APP_WORKER_MAX_ATTEMPTS", cfg.WorkerMaxAttempts); err != nil {
		return Config{}, err
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func (c Config) Validate() error {
	var problems []error
	if strings.TrimSpace(c.Addr) == "" {
		problems = append(problems, errors.New("APP_ADDR is required"))
	}
	if strings.TrimSpace(c.DatabasePath) == "" {
		problems = append(problems, errors.New("APP_DATABASE_PATH is required"))
	}
	if c.SessionTTL <= 0 {
		problems = append(problems, errors.New("APP_SESSION_TTL must be positive"))
	}
	if c.WorkerPollInterval <= 0 || c.WorkerAttemptTimeout <= 0 {
		problems = append(problems, errors.New("worker durations must be positive"))
	}
	if c.WorkerMaxAttempts < 1 || c.WorkerMaxAttempts > 100 {
		problems = append(problems, errors.New("APP_WORKER_MAX_ATTEMPTS must be between 1 and 100"))
	}
	if c.ShutdownTimeout <= 0 {
		problems = append(problems, errors.New("APP_SHUTDOWN_TIMEOUT must be positive"))
	}
	if !strings.Contains(c.BootstrapEmail, "@") {
		problems = append(problems, errors.New("APP_BOOTSTRAP_EMAIL must be an email"))
	}
	if len(c.BootstrapPassword) < 12 {
		problems = append(problems, errors.New("APP_BOOTSTRAP_PASSWORD must contain at least 12 characters"))
	}
	return errors.Join(problems...)
}

func value(key, fallback string) string {
	if found, ok := os.LookupEnv(key); ok {
		return found
	}
	return fallback
}

func duration(key string, fallback time.Duration) (time.Duration, error) {
	raw := value(key, fallback.String())
	parsed, err := time.ParseDuration(raw)
	if err != nil {
		return 0, fmt.Errorf("parse %s: %w", key, err)
	}
	return parsed, nil
}

func integer(key string, fallback int) (int, error) {
	raw := value(key, strconv.Itoa(fallback))
	parsed, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("parse %s: %w", key, err)
	}
	return parsed, nil
}
