data "aws_availability_zones" "available" {
  state = "available"
}

locals {
  name_prefix = "${var.project}-${var.environment}"

  common_tags = {
    Project     = var.project
    Environment = var.environment
    ManagedBy   = "terraform"
  }

  # Use the first 3 AZs in the region.
  azs = slice(data.aws_availability_zones.available.names, 0, 3)

  # Subnets carved from the VPC CIDR using /4 increments.
  private_subnets = [for i, _ in local.azs : cidrsubnet(var.vpc_cidr, 4, i)]
  public_subnets  = [for i, _ in local.azs : cidrsubnet(var.vpc_cidr, 4, i + 4)]
  intra_subnets   = [for i, _ in local.azs : cidrsubnet(var.vpc_cidr, 4, i + 8)]

  kafka_brokers = var.enable_msk ? try(aws_msk_cluster.this[0].bootstrap_brokers, "") : ""
}
