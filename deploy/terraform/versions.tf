terraform {
  required_version = ">= 1.6"

  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 5.0"
    }
    kubernetes = {
      source  = "hashicorp/kubernetes"
      version = "~> 2.27"
    }
    helm = {
      source  = "hashicorp/helm"
      version = "~> 2.13"
    }
  }

  # Uncomment and configure before first apply.
  # backend "s3" {
  #   bucket         = "<your-tfstate-bucket>"
  #   key            = "audit-platform/terraform.tfstate"
  #   region         = "eu-west-2"
  #   dynamodb_table = "<your-lock-table>"
  #   encrypt        = true
  # }
}
