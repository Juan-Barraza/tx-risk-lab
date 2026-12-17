locals {
  name_prefix = "${var.project_name}-${var.environment}"
}

module "vpc" {
  source = "../../modules/vpc"

  name_prefix        = local.name_prefix
  vpc_cidr           = var.vpc_cidr
  az_count           = 2
  single_nat_gateway = var.single_nat_gateway
}

module "ecr" {
  source = "../../modules/ecr"

  repository_name = "${var.project_name}-api"
  max_image_count = 10
}

module "secrets" {
  source = "../../modules/secrets"

  name_prefix = local.name_prefix
  db_username = var.db_username
  db_name     = var.db_name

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

  name_prefix        = local.name_prefix
  vpc_id             = module.vpc.vpc_id
  private_subnet_ids = module.vpc.private_subnet_ids
  instance_class     = var.db_instance_class
  db_name            = var.db_name
  db_username        = var.db_username
  db_password        = module.secrets.db_password
  multi_az           = var.db_multi_az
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