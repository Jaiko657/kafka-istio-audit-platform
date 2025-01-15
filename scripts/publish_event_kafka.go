package main

import (
	"encoding/json"
	"log"
	"os"
	"time"

	"github.com/auditlogvisibility/platform/internal/model"
	"github.com/confluentinc/confluent-kafka-go/v2/kafka"
)

func main() {
	brokers := getEnv("KAFKA_BROKERS", "localhost:9092")
	topic := getEnv("KAFKA_TOPIC_AUDIT", "audit.events.v1")
	tenantID := getEnv("TENANT_ID", "tnt_123")

	p, err := kafka.NewProducer(&kafka.ConfigMap{
		"bootstrap.servers": brokers,
	})
	if err != nil {
		log.Fatal(err)
	}
	defer p.Close()

	env := &model.EventEnvelope{
		Meta: model.Meta{
			EventId:    "b2c3d4e5-f6a7-8901-bcde-f12345678901",
			TenantId:   tenantID,
			Service:    "kafka-publisher",
			Env:        "dev",
			Schema:     "audit.v1",
			Version:    1,
			OccurredAt: time.Now().UTC().Format(time.RFC3339Nano),
		},
		Action: model.Action{
			Type:   "CREATE",
			Name:   "item.created",
			Result: "SUCCESS",
		},
	}

	payload, err := json.Marshal(env)
	if err != nil {
		log.Fatal(err)
	}

	if err := p.Produce(&kafka.Message{
		TopicPartition: kafka.TopicPartition{Topic: &topic, Partition: kafka.PartitionAny},
		Key:            []byte(tenantID),
		Value:          payload,
	}, nil); err != nil {
		log.Fatal(err)
	}

	p.Flush(3000)
	log.Printf("published event_id=%s to topic=%s", env.Meta.EventId, topic)
}

func getEnv(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}
