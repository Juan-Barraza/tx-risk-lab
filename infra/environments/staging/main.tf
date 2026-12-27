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
    db_sslmode                  = "require"
    rate_limit_requests         = tostring(var.rate_limit_requests)
    rate_limit_window           = var.rate_limit_window
    rate_limit_fail_open        = tostring(var.rate_limit_fail_open)
    velocity_failure_policy     = var.velocity_failure_policy
    rate_limit_requests         = tostring(var.rate_limit_requests)
    rate_limit_window           = var.rate_limit_window
    rate_limit_fail_open        = tostring(var.rate_limit_fail_open)
    outbox_poll_interval        = var.outbox_poll_interval
    outbox_batch_size           = tostring(var.outbox_batch_size)
    outbox_base_backoff         = var.outbox_base_backoff
    outbox_max_backoff          = var.outbox_max_backoff
    outbox_circuit_open_delay   = var.outbox_circuit_open_delay
    outbox_publish_timeout      = var.outbox_publish_timeout
    outbox_cb_failure_threshold = tostring(var.outbox_cb_failure_threshold)
    outbox_cb_reset_timeout     = var.outbox_cb_reset_timeout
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

module "alb" {
  source = "../../modules/alb"

  name_prefix                        = local.name_prefix
  vpc_id                             = module.vpc.vpc_id
  public_subnet_ids                  = module.vpc.public_subnet_ids
  target_port                        = var.api_container_port
  origin_verify_value                = module.secrets.origin_verify_value
  alb_certificate_arn                = var.alb_certificate_arn
  restrict_to_cloudfront_prefix_list = var.restrict_to_cloudfront_prefix_list
  enable_deletion_protection         = var.alb_enable_deletion_protection
}

module "sqs" {
  source = "../../modules/sqs"

  name_prefix               = local.name_prefix
  enable_sqs                = var.enable_sqs
  fifo_queue                = var.sqs_fifo_queue
  message_retention_seconds = var.sqs_message_retention_seconds
}


module "ecs" {
  source = "../../modules/ecs"

  name_prefix                  = local.name_prefix
  vpc_id                       = module.vpc.vpc_id
  private_subnet_ids           = module.vpc.private_subnet_ids
  alb_security_group_id        = module.alb.security_group_id
  alb_arn_suffix               = module.alb.alb_arn_suffix
  target_group_arn             = module.alb.target_group_arn
  target_group_arn_suffix      = module.alb.target_group_arn_suffix
  rds_security_group_id        = module.rds.security_group_id
  rds_host                     = module.rds.db_address
  app_env                      = var.environment
  outbox_webhook_url           = var.outbox_webhook_url
  rds_port                     = module.rds.db_port
  redis_security_group_id      = module.elasticache.security_group_id
  redis_host                   = module.elasticache.redis_host
  redis_port                   = module.elasticache.redis_port
  enable_redis_tls             = var.enable_redis_tls
  db_credentials_secret_arn    = module.secrets.db_credentials_secret_arn
  redis_auth_secret_arn        = module.secrets.redis_auth_secret_arn
  ssm_parameter_arns           = module.secrets.ssm_parameter_arns
  ecr_repository_url           = module.ecr.repository_url
  image_tag                    = var.api_image_tag
  container_port               = var.api_container_port
  task_cpu                     = var.ecs_task_cpu
  task_memory                  = var.ecs_task_memory
  desired_count                = var.ecs_desired_count
  min_capacity                 = var.ecs_min_capacity
  max_capacity                 = var.ecs_max_capacity
  enable_container_insights    = var.ecs_enable_container_insights
  enable_execute_command       = var.ecs_enable_execute_command
  enable_request_count_scaling = var.ecs_enable_request_count_scaling
  log_retention_days           = var.ecs_log_retention_days
  outbox_publisher             = var.enable_sqs ? var.outbox_publisher : ""
  outbox_sqs_queue_url         = module.sqs.queue_url
  enable_outbox_sqs            = var.enable_sqs
  outbox_sqs_queue_arn         = module.sqs.queue_arn
}

module "cloudfront" {
  source = "../../modules/cloudfront"

  name_prefix            = local.name_prefix
  alb_dns_name           = module.alb.alb_dns_name
  origin_verify_value    = module.secrets.origin_verify_value
  origin_protocol_policy = var.alb_certificate_arn != "" ? "https-only" : "http-only"
  price_class            = var.cloudfront_price_class
  enable_custom_domain   = var.enable_custom_domain
  domain_name            = var.domain_name
  route53_zone_name      = var.route53_zone_name
}


module "observability" {
  source = "../../modules/observability"

  name_prefix                = local.name_prefix
  alb_arn_suffix             = module.alb.alb_arn_suffix
  target_group_arn_suffix    = module.alb.target_group_arn_suffix
  ecs_cluster_name           = module.ecs.cluster_name
  ecs_service_name           = module.ecs.service_name
  ecs_log_group_name         = module.ecs.log_group_name
  rds_instance_id            = module.rds.db_instance_id
  redis_replication_group_id = module.elasticache.replication_group_id

  enable_dashboard          = var.enable_observability_dashboard
  enable_alarms             = var.enable_observability_alarms
  enable_extended_alarms    = var.enable_extended_alarms
  enable_log_metric_filters = var.enable_log_metric_filters
  alert_email               = var.alert_email
  rds_connections_threshold = var.rds_connections_alarm_threshold

  sqs_queue_name = module.sqs.queue_name
  sqs_dlq_name   = module.sqs.dlq_name
}

module "cicd" {
  source = "../../modules/cicd"

  name_prefix                  = local.name_prefix
  enable_cicd                  = var.enable_cicd
  vpc_id                       = module.vpc.vpc_id
  private_subnet_ids           = module.vpc.private_subnet_ids
  instance_type                = var.cicd_instance_type
  ami_architecture             = var.cicd_ami_architecture
  root_volume_size_gb          = var.cicd_root_volume_size_gb
  enable_sonarqube             = var.cicd_enable_sonarqube
  enable_webhook_proxy         = var.cicd_enable_webhook_proxy
  log_retention_days           = var.ecs_log_retention_days
  ecr_repository_arn           = module.ecr.repository_arn
  ecs_service_arns             = [module.ecs.service_arn]
  ecs_pass_role_arns           = [module.ecs.execution_role_arn, module.ecs.task_role_arn]
  enable_rds_migrations_access = var.cicd_enable_rds_migrations_access
  rds_security_group_id        = module.rds.security_group_id
  jenkins_image                = var.cicd_jenkins_image
  aws_region                   = var.aws_region
  ecr_repository_name          = module.ecr.repository_name
  ecs_container_name           = module.ecs.container_name
  ecs_staging_cluster_name     = module.ecs.cluster_name
  ecs_staging_service_name     = module.ecs.service_name
  ecs_staging_task_family      = module.ecs.task_family
  ecs_prod_cluster_name        = var.cicd_ecs_prod_cluster_name
  ecs_prod_service_name        = var.cicd_ecs_prod_service_name
  ecs_prod_task_family         = var.cicd_ecs_prod_task_family
}
