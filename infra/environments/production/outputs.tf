output "vpc_id" {
  value = module.vpc.vpc_id
}

output "public_subnet_ids" {
  value = module.vpc.public_subnet_ids
}

output "private_subnet_ids" {
  value = module.vpc.private_subnet_ids
}

output "ecr_repository_url" {
  value = data.aws_ecr_repository.api_repository.repository_url
}

output "rds_address" {
  value = module.rds.db_address
}

output "redis_host" {
  value = module.elasticache.redis_host
}

output "db_credentials_secret_arn" {
  value = module.secrets.db_credentials_secret_arn
}

output "api_url" {
  value = module.cloudfront.api_url
}

output "alb_dns_name" {
  value = module.alb.alb_dns_name
}

output "ecs_cluster_name" {
  value = module.ecs.cluster_name
}

output "ecs_service_name" {
  value = module.ecs.service_name
}

output "ecs_log_group_name" {
  value = module.ecs.log_group_name
}

output "cloudwatch_dashboard_name" {
  value = module.observability.dashboard_name
}

output "alerts_sns_topic_arn" {
  value = module.observability.alerts_topic_arn
}

output "cicd_instance_id" {
  value = module.cicd.instance_id
}

output "github_webhook_url" {
  value = module.cicd.github_webhook_url
}

output "github_webhook_secret_arn" {
  value = module.cicd.github_webhook_secret_arn
}


output "sqs_outbox_queue_url" {
  value = module.sqs.queue_url
}

output "sqs_outbox_dlq_url" {
  value = module.sqs.dlq_url
}