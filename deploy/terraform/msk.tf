# ─── Security group ───────────────────────────────────────────────────────────

resource "aws_security_group" "msk" {
  count = var.enable_msk ? 1 : 0

  name_prefix = "${local.name_prefix}-msk-"
  description = "Allow Kafka plaintext inbound from EKS nodes only."
  vpc_id      = module.vpc.vpc_id

  ingress {
    description     = "Kafka plaintext from EKS nodes"
    from_port       = 9092
    to_port         = 9092
    protocol        = "tcp"
    security_groups = [module.eks.node_security_group_id]
  }

  ingress {
    description     = "Kafka TLS from EKS nodes"
    from_port       = 9094
    to_port         = 9094
    protocol        = "tcp"
    security_groups = [module.eks.node_security_group_id]
  }

  egress {
    from_port   = 0
    to_port     = 0
    protocol    = "-1"
    cidr_blocks = ["0.0.0.0/0"]
  }

  lifecycle {
    create_before_destroy = true
  }
}

# ─── Cluster configuration ────────────────────────────────────────────────────

resource "aws_msk_configuration" "this" {
  count = var.enable_msk ? 1 : 0

  name          = "${local.name_prefix}-kafka-config"
  kafka_versions = [var.msk_kafka_version]

  server_properties = <<-EOT
    auto.create.topics.enable=false
    default.replication.factor=2
    min.insync.replicas=1
    num.partitions=3
    log.retention.hours=168
    offsets.topic.replication.factor=2
  EOT
}

# ─── MSK cluster ──────────────────────────────────────────────────────────────

resource "aws_msk_cluster" "this" {
  count = var.enable_msk ? 1 : 0

  cluster_name           = "${local.name_prefix}-kafka"
  kafka_version          = var.msk_kafka_version
  number_of_broker_nodes = var.msk_broker_count

  broker_node_group_info {
    instance_type   = var.msk_broker_instance_type
    client_subnets  = module.vpc.private_subnets
    security_groups = [aws_security_group.msk[0].id]

    storage_info {
      ebs_storage_info {
        volume_size = var.msk_volume_size
      }
    }
  }

  configuration_info {
    arn      = aws_msk_configuration.this[0].arn
    revision = aws_msk_configuration.this[0].latest_revision
  }

  client_authentication {
    unauthenticated = true
  }

  encryption_info {
    encryption_in_transit {
      # Allow both TLS and plaintext so clients can connect either way.
      client_broker = "TLS_PLAINTEXT"
      in_cluster    = true
    }
  }

  # Expose JMX and node exporter metrics to Prometheus.
  open_monitoring {
    prometheus {
      jmx_exporter {
        enabled_in_broker = true
      }
      node_exporter {
        enabled_in_broker = true
      }
    }
  }

  # MSK clusters can take 15-30 min to provision.
  timeouts {
    create = "60m"
    update = "60m"
    delete = "30m"
  }
}

# ─── Topics ───────────────────────────────────────────────────────────────────
# The AWS provider has no aws_msk_topic resource. Topics are created by running
# a Kubernetes Job that calls kafka-topics.sh against the bootstrap brokers.
# See deploy/k8s/jobs/create-topics.yaml for the Job manifest.
# Alternatively, run the scripts/create_topics.sh script from a host that can
# reach the MSK brokers (e.g. a bastion inside the VPC).
