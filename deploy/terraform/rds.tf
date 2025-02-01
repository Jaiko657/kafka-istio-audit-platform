# ─── Security group ───────────────────────────────────────────────────────────

resource "aws_security_group" "rds" {
  name_prefix = "${local.name_prefix}-rds-"
  description = "Allow Postgres inbound from EKS nodes only."
  vpc_id      = module.vpc.vpc_id

  ingress {
    description     = "Postgres from EKS node security group"
    from_port       = 5432
    to_port         = 5432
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

# ─── Subnet group ─────────────────────────────────────────────────────────────

resource "aws_db_subnet_group" "this" {
  name        = "${local.name_prefix}-db-subnets"
  description = "Subnet group for audit platform RDS — uses intra subnets (no internet route)."
  subnet_ids  = module.vpc.intra_subnets
}

# ─── Parameter group ──────────────────────────────────────────────────────────

resource "aws_db_parameter_group" "postgres" {
  name_prefix = "${local.name_prefix}-pg16-"
  family      = "postgres16"
  description = "Custom parameter group for audit platform."

  parameter {
    name  = "log_statement"
    value = "ddl"
  }

  parameter {
    name  = "log_min_duration_statement"
    value = "1000"
  }

  lifecycle {
    create_before_destroy = true
  }
}

# ─── RDS instance ─────────────────────────────────────────────────────────────

resource "aws_db_instance" "postgres" {
  identifier_prefix = "${local.name_prefix}-pg-"

  engine         = "postgres"
  engine_version = "16"
  instance_class = var.db_instance_class

  allocated_storage     = 20
  max_allocated_storage = 100 # autoscaling storage up to 100 GiB
  storage_type          = "gp3"
  storage_encrypted     = true

  db_name  = var.db_name
  username = var.db_username
  password = var.db_password

  multi_az               = var.db_multi_az
  db_subnet_group_name   = aws_db_subnet_group.this.name
  vpc_security_group_ids = [aws_security_group.rds.id]
  parameter_group_name   = aws_db_parameter_group.postgres.name

  backup_retention_period    = 7
  backup_window              = "03:00-04:00"
  maintenance_window         = "Mon:04:00-Mon:05:00"
  auto_minor_version_upgrade = true

  # Prevent accidental deletion in production.
  deletion_protection = var.environment == "prod"
  skip_final_snapshot = var.environment != "prod"

  final_snapshot_identifier = "${local.name_prefix}-final"
}
