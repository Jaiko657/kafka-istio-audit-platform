# ─── Common ──────────────────────────────────────────────────────────────────

variable "aws_region" {
  description = "AWS region to deploy into."
  type        = string
  default     = "eu-west-2"
}

variable "project" {
  description = "Project name used as a prefix for all resource names."
  type        = string
  default     = "auditlog"
}

variable "environment" {
  description = "Deployment environment (dev/stage/prod)."
  type        = string
  default     = "dev"

  validation {
    condition     = contains(["dev", "stage", "prod"], var.environment)
    error_message = "environment must be one of: dev, stage, prod."
  }
}

# ─── Networking ───────────────────────────────────────────────────────────────

variable "vpc_cidr" {
  description = "CIDR block for the VPC."
  type        = string
  default     = "10.0.0.0/16"
}

# ─── EKS ─────────────────────────────────────────────────────────────────────

variable "eks_cluster_version" {
  description = "Kubernetes version for the EKS cluster."
  type        = string
  default     = "1.31"
}

variable "eks_node_instance_types" {
  description = "EC2 instance types for the managed node group."
  type        = list(string)
  default     = ["t3.medium"]
}

variable "eks_node_desired_size" {
  description = "Desired number of worker nodes."
  type        = number
  default     = 2
}

variable "eks_node_min_size" {
  description = "Minimum number of worker nodes."
  type        = number
  default     = 1
}

variable "eks_node_max_size" {
  description = "Maximum number of worker nodes."
  type        = number
  default     = 4
}

# ─── RDS ─────────────────────────────────────────────────────────────────────

variable "db_instance_class" {
  description = "RDS instance type."
  type        = string
  default     = "db.t3.micro"
}

variable "db_name" {
  description = "Name of the Postgres database."
  type        = string
  default     = "audit"
}

variable "db_username" {
  description = "Master username for RDS."
  type        = string
  default     = "auditadmin"
}

variable "db_password" {
  description = "Master password for RDS. Use Secrets Manager or IRSA in production."
  type        = string
  sensitive   = true
}

variable "db_multi_az" {
  description = "Enable Multi-AZ for RDS (recommended for prod)."
  type        = bool
  default     = false
}

# ─── MSK ─────────────────────────────────────────────────────────────────────

variable "enable_msk" {
  description = "Whether to provision an MSK Kafka cluster."
  type        = bool
  default     = true
}

variable "msk_kafka_version" {
  description = "Apache Kafka version for MSK."
  type        = string
  default     = "3.6.0"
}

variable "msk_broker_instance_type" {
  description = "MSK broker instance type."
  type        = string
  default     = "kafka.t3.small"
}

variable "msk_broker_count" {
  description = "Number of MSK broker nodes. Must equal the number of AZs used."
  type        = number
  default     = 3
}

variable "msk_volume_size" {
  description = "EBS volume size in GiB per MSK broker."
  type        = number
  default     = 20
}

# ─── Helm / Apps ─────────────────────────────────────────────────────────────

variable "ecr_registry" {
  description = "ECR registry URL (e.g. 123456789012.dkr.ecr.eu-west-2.amazonaws.com)."
  type        = string
  default     = ""
}

variable "app_image_tag" {
  description = "Docker image tag for all application services."
  type        = string
  default     = "latest"
}

variable "istio_version" {
  description = "Istio Helm chart version."
  type        = string
  default     = "1.23.3"
}

variable "query_api_key_map" {
  description = "Comma-separated API key to tenant mapping (key=tenant,key2=tenant2)."
  type        = string
  sensitive   = true
  default     = "changeme=tnt_prod"
}
