package queues

import (
	"Notification-Server/helpers"
	"crypto/tls"
	"fmt"
	"log"
	"time"

	"github.com/hibiken/asynq"
)

var EmailQueueClient *asynq.Client

func InitEmailQueueClient() {
	if !helpers.IsRedisConfigured() {
		log.Println("[queues] Redis not configured — skipping queue client init (stub mode)")
		return
	}
	redisHost, redisPassword, redisUsername, redisPort := helpers.GetRedisConfig()

	log.Printf("Connecting to Redis at %s:%s", redisHost, redisPort)

	tlsConfig := &tls.Config{
		MinVersion: tls.VersionTLS12,
	}

	EmailQueueClient = asynq.NewClient(asynq.RedisClientOpt{
		Addr:         fmt.Sprintf("%s:%s", redisHost, redisPort),
		Password:     redisPassword,
		Username:     redisUsername,
		DB:           0,
		PoolSize:     10,
		DialTimeout:  10 * time.Second,
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 30 * time.Second,
		TLSConfig:    tlsConfig,
	})

	if EmailQueueClient == nil {
		panic("Failed to create email queue client")
	}

	// Test the connection by trying to ping Redis
	err := EmailQueueClient.Ping()
	if err != nil {
		panic("Failed to connect to Redis for email queue client: " + err.Error())
	} else {
		log.Println("Ping successful")
	}

	time.Sleep(1 * time.Second)

	log.Println("Email queue client initialized successfully")

	// defer EmailQueueClient.Close()
}
