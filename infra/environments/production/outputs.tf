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