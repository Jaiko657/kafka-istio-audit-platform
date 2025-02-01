package main

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"github.com/auditlogvisibility/platform/internal/model"
	"github.com/confluentinc/confluent-kafka-go/v2/kafka"
	"github.com/jackc/pgx/v5/pgxpool"
)

type kafkaConsumer struct {
	pool     *pgxpool.Pool
	consumer *kafka.Consumer
	dlqProd  *kafka.Producer
	dlqTopic string
}

type dlqPayload struct {
	Original  []byte `json:"original"`
	Error     string `json:"error"`
	Timestamp string `json:"timestamp"`
	Topic     string `json:"topic"`
	Partition int32  `json:"partition"`
	Offset    int64  `json:"offset"`
}

func newKafkaConsumer(pool *pgxpool.Pool, brokers, group, auditTopic, dlqTopic string) (*kafkaConsumer, error) {
	c, err := kafka.NewConsumer(&kafka.ConfigMap{
		"bootstrap.servers":  brokers,
		"group.id":           group,
		"auto.offset.reset":  "earliest",
		"enable.auto.commit": false,
	})
	if err != nil {
		return nil, err
	}

	p, err := kafka.NewProducer(&kafka.ConfigMap{
		"bootstrap.servers": brokers,
	})
	if err != nil {
		c.Close()
		return nil, err
	}

	if err := c.SubscribeTopics([]string{auditTopic}, nil); err != nil {
		c.Close()
		p.Close()
		return nil, err
	}

	return &kafkaConsumer{
		pool:     pool,
		consumer: c,
		dlqProd:  p,
		dlqTopic: dlqTopic,
	}, nil
}

func (kc *kafkaConsumer) run(ctx context.Context) {
	defer kc.consumer.Close()
	defer kc.dlqProd.Close()

	for {
		select {
		case <-ctx.Done():
			return
		default:
			ev := kc.consumer.Poll(200)
			if ev == nil {
				continue
			}
			switch e := ev.(type) {
			case *kafka.Message:
				kc.handle(ctx, e)
			case kafka.Error:
				slog.Error("kafka poll error", "err", e)
			}
		}
	}
}

func (kc *kafkaConsumer) handle(ctx context.Context, msg *kafka.Message) {
	var env model.EventEnvelope
	if err := json.Unmarshal(msg.Value, &env); err != nil {
		kc.sendDLQ(msg, "json parse failed: "+err.Error())
		kc.consumer.CommitMessage(msg)
		return
	}

	st, err := ProcessEvent(ctx, kc.pool, &env, "kafka")
	if err != nil {
		slog.Error("kafka ProcessEvent failed, offset not committed", "err", err, "event_id", env.Meta.EventId)
		return
	}

	if st == StatusRejected {
		kc.sendDLQ(msg, "validation rejected for event_id="+env.Meta.EventId)
	}

	slog.Info("kafka ingest", "status", ingestStatusString(st), "event_id", env.Meta.EventId)
	kc.consumer.CommitMessage(msg)
}

func (kc *kafkaConsumer) sendDLQ(msg *kafka.Message, reason string) {
	topic := *msg.TopicPartition.Topic
	payload, _ := json.Marshal(dlqPayload{
		Original:  msg.Value,
		Error:     reason,
		Timestamp: time.Now().UTC().Format(time.RFC3339),
		Topic:     topic,
		Partition: msg.TopicPartition.Partition,
		Offset:    int64(msg.TopicPartition.Offset),
	})
	kc.dlqProd.Produce(&kafka.Message{
		TopicPartition: kafka.TopicPartition{Topic: &kc.dlqTopic, Partition: kafka.PartitionAny},
		Value:          payload,
	}, nil)
	kc.dlqProd.Flush(1000)
	slog.Warn("event sent to DLQ", "reason", reason)
}

func ingestStatusString(st IngestStatus) string {
	switch st {
	case StatusInserted:
		return "inserted"
	case StatusDuplicate:
		return "duplicate"
	case StatusRejected:
		return "rejected"
	default:
		return "unknown"
	}
}
