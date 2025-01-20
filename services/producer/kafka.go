package main

import (
	"encoding/json"

	"github.com/auditlogvisibility/platform/internal/model"
	"github.com/confluentinc/confluent-kafka-go/v2/kafka"
)

type kafkaPublisher struct {
	producer *kafka.Producer
	topic    string
}

func newKafkaPublisher(brokers, topic string) (*kafkaPublisher, error) {
	p, err := kafka.NewProducer(&kafka.ConfigMap{
		"bootstrap.servers": brokers,
	})
	if err != nil {
		return nil, err
	}
	return &kafkaPublisher{producer: p, topic: topic}, nil
}

func (kp *kafkaPublisher) publishOne(env *model.EventEnvelope) error {
	payload, err := json.Marshal(env)
	if err != nil {
		return err
	}
	t := kp.topic
	return kp.producer.Produce(&kafka.Message{
		TopicPartition: kafka.TopicPartition{Topic: &t, Partition: kafka.PartitionAny},
		Key:            []byte(env.Meta.TenantId),
		Value:          payload,
	}, nil)
}

func (kp *kafkaPublisher) close() {
	kp.producer.Flush(3000)
	kp.producer.Close()
}
