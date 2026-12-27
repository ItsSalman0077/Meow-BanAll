package config

import (
	"os"
	"strconv"
	"strings"
)

type Config struct {
	BotToken     string
	APIID        int
	APIHash      string
	OwnerIDs     map[int64]bool
	PrimaryOwner int64
	MongoURL    string
	DBName      string
	LoggerID     int64
	OwnerURL     string
	SourceURL    string
	SupportURL   string
	ChannelURL   string
	StartImage   string
	ActionDelay  int // milliseconds between bulk actions
}

func Load() *Config {
	owners := make(map[int64]bool)
	var primary int64
	for _, key := range []string{"OWNER_ID", "OWNER_IDS"} {
		raw := strings.TrimSpace(os.Getenv(key))
		if raw == "" {
			continue
		}
		for _, part := range strings.Split(raw, ",") {
			if id, err := strconv.ParseInt(strings.TrimSpace(part), 10, 64); err == nil && id != 0 {
				owners[id] = true
				if primary == 0 {
					primary = id
				}
			}
		}
	}
	delay := int(getEnvInt64("ACTION_DELAY_MS", 150))
	if delay < 50 {
		delay = 50
	}
	ownerURL := getEnv("OWNER_URL", "")
	if ownerURL == "" && primary != 0 {
		ownerURL = "tg://user?id=" + strconv.FormatInt(primary, 10)
	}
	return &Config{
		BotToken:     getEnv("BOT_TOKEN", ""),
		APIID:        int(getEnvInt64("API_ID", 0)),
		APIHash:      getEnv("API_HASH", ""),
		OwnerIDs:     owners,
		PrimaryOwner: primary,
		MongoURL:     getEnv("MONGO_URL", getEnv("MONGO_DB_URI", getEnv("MONGODB_URI", ""))),
		DBName:       getEnv("DB_NAME", "meow_banall"),
		LoggerID:     getEnvInt64("LOGGER_ID", 0),
		OwnerURL:     ownerURL,
		SourceURL:    getEnv("SOURCE_URL", "https://github.com/Kanha-Team/Meow-BanAll"),
		SupportURL:   getEnv("SUPPORT_URL", "https://t.me/MeowClone"),
		ChannelURL:   getEnv("CHANNEL_URL", "https://t.me/MeowCloner"),
		StartImage:   getEnv("START_IMAGE", "https://anubox.vercel.app/1798345014347.jpg"),
		ActionDelay:  delay,
	}
}

func getEnv(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func getEnvInt64(key string, fallback int64) int64 {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return fallback
	}
	return v
}
