locals {
  name_prefix = "${var.project_name}-${var.environment}"
}

data "aws_ecr_repository" "api_repository" {
  name = "${var.project_name}-api"
}

module "vpc" {
  source = "../../modules/vpc"

  name_prefix        = local.name_prefix
  vpc_cidr           = var.vpc_cidr
  az_count           = 2
  single_nat_gateway = var.single_nat_gateway
}

module "secrets" {
  source = "../../modules/secrets"

  name_prefix             = local.name_prefix
  db_username             = var.db_username
  db_name                 = var.db_name
  recovery_window_in_days = var.secret_recovery_window_days

  app_config = {
    db_sslmode              = "require"
    rate_limit_requests     = tostring(var.rate_limit_requests)
    rate_limit_window       = var.rate_limit_window
    rate_limit_fail_open    = tostring(var.rate_limit_fail_open)
    velocity_failure_policy = var.velocity_failure_policy
  }
}

module "rds" {
  source = "../../modules/rds"

  name_prefix             = local.name_prefix
  vpc_id                  = module.vpc.vpc_id
  private_subnet_ids      = module.vpc.private_subnet_ids
  instance_class          = var.db_instance_class
  db_name                 = var.db_name
  db_username             = var.db_username
  db_password             = module.secrets.db_password
  multi_az                = var.db_multi_az
  backup_retention_period = var.db_backup_retention_period
  skip_final_snapshot     = var.db_skip_final_snapshot
  deletion_protection     = var.db_deletion_protection
}

module "elasticache" {
  source = "../../modules/elasticache"

  name_prefix                = local.name_prefix
  vpc_id                     = module.vpc.vpc_id
  private_subnet_ids         = module.vpc.private_subnet_ids
  node_type                  = var.redis_node_type
  num_cache_clusters         = var.redis_num_cache_clusters
  transit_encryption_enabled = var.enable_redis_tls
  auth_token                 = module.secrets.redis_auth_token
}