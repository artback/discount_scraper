package config

import (
	"errors"
	"fmt"
	"grocery_scraper/internal/models"
	"log"

	"github.com/fsnotify/fsnotify"

	"github.com/spf13/viper"
)

// Config holds the application configuration parameters.
type Config struct {
	DBConn   string
	Stores   []models.Store
	AIAPIKey string
}

// Global constants for configuration keys
const (
	DBHostKey     = "DB_HOST"
	DBPortKey     = "DB_PORT"
	DBUserKey     = "DB_USER"
	DBPasswordKey = "DB_PASSWORD"
	DBNameKey     = "DB_NAME"
	StoresKey     = "stores"
	AIAPIKey      = "AI_API_KEY"
)

// Init initializes Viper, sets defaults, and constructs the DSN.
func Init() *Config {
	viper.SetConfigName("config")
	viper.SetConfigType("yaml")
	viper.AddConfigPath(".")

	if err := viper.ReadInConfig(); err != nil {
		var configFileNotFoundError viper.ConfigFileNotFoundError
		if errors.As(err, &configFileNotFoundError) {
			log.Println("config.yaml not found, using default stores and environment variables.")
		}
	}

	viper.SetEnvPrefix("APP")
	viper.AutomaticEnv()

	dsn := buildDSN()
	var stores []models.Store
	if err := viper.UnmarshalKey(StoresKey, &stores); err != nil {
		log.Fatalf("Fatal Error: could not unmarshal stores configuration: %v", err)
	}

	// Default chain to "ica" if not specified
	for i := range stores {
		if stores[i].Chain == "" {
			stores[i].Chain = "ica"
		}
	}

	viper.OnConfigChange(func(e fsnotify.Event) {
	})

	viper.WatchConfig()

	return &Config{
		DBConn:   dsn,
		Stores:   stores,
		AIAPIKey: viper.GetString(AIAPIKey),
	}
}

// buildDSN constructs the PostgreSQL DSN from individual config values read by Viper.
func buildDSN() string {
	host := viper.GetString(DBHostKey)
	port := viper.GetString(DBPortKey)
	user := viper.GetString(DBUserKey)
	password := viper.GetString(DBPasswordKey)
	dbname := viper.GetString(DBNameKey)

	if host == "" || user == "" || dbname == "" {
		log.Fatalf("Fatal Error: Missing mandatory database configuration (Host: %s, User: %s, DB Name: %s). Check ENV variables or config file.", host, user, dbname)
	}

	dsn := fmt.Sprintf(
		"host=%s user=%s password=%s dbname=%s port=%s sslmode=disable TimeZone=Europe/Stockholm",
		host, user, password, dbname, port,
	)
	return dsn
}
