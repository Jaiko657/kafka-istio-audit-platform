#!/bin/bash
set -e
KAFKA_BROKERS="${KAFKA_BROKERS:-localhost:9092}"

docker run --rm --network host confluentinc/cp-kafka:7.5.0 kafka-topics \
  --bootstrap-server "$KAFKA_BROKERS" \
  --create \
  --topic audit.events.v1 \
  --partitions 3 \
  --replication-factor 1 \
  --if-not-exists

docker run --rm --network host confluentinc/cp-kafka:7.5.0 kafka-topics \
  --bootstrap-server "$KAFKA_BROKERS" \
  --create \
  --topic audit.events.dlq.v1 \
  --partitions 1 \
  --replication-factor 1 \
  --if-not-exists
