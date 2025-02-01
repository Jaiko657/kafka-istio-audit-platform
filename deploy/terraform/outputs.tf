# ─── VPC ─────────────────────────────────────────────────────────────────────

output "vpc_id" {
  description = "ID of the VPC."
  value       = module.vpc.vpc_id
}

output "private_subnet_ids" {
  description = "IDs of the private subnets."
  value       = module.vpc.private_subnets
}

output "intra_subnet_ids" {
  description = "IDs of the intra (DB) subnets."
  value       = module.vpc.intra_subnets
}

# ─── EKS ─────────────────────────────────────────────────────────────────────

output "eks_cluster_name" {
  description = "EKS cluster name."
  value       = module.eks.cluster_name
}

output "eks_cluster_endpoint" {
  description = "Kubernetes API server endpoint."
  value       = module.eks.cluster_endpoint
}

output "eks_oidc_provider_arn" {
  description = "OIDC provider ARN for IRSA."
  value       = module.eks.oidc_provider_arn
}

output "configure_kubectl" {
  description = "Run this command to configure kubectl for the cluster."
  value       = "aws eks update-kubeconfig --region ${var.aws_region} --name ${module.eks.cluster_name}"
}

# ─── RDS ─────────────────────────────────────────────────────────────────────

output "rds_endpoint" {
  description = "RDS Postgres endpoint (host:port)."
  value       = "${aws_db_instance.postgres.address}:${aws_db_instance.postgres.port}"
}

output "rds_db_name" {
  description = "Postgres database name."
  value       = aws_db_instance.postgres.db_name
}

# ─── MSK ─────────────────────────────────────────────────────────────────────

output "msk_bootstrap_brokers" {
  description = "MSK plaintext bootstrap broker string (empty if MSK disabled)."
  value       = local.kafka_brokers
}

output "msk_cluster_arn" {
  description = "MSK cluster ARN (empty if MSK disabled)."
  value       = var.enable_msk ? aws_msk_cluster.this[0].arn : ""
}
