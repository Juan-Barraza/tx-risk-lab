output "db_password" {
  value     = random_password.db_password.result
  sensitive = true
}

output "redis_auth_token" {
  value     = random_password.redis_auth_token.result
  sensitive = true
}

output "origin_verify_value" {
  value     = random_password.origin_verify.result
  sensitive = true
}

output "db_credentials_secret_arn" {
  value = aws_secretsmanager_secret.db_credentials.arn
}

output "redis_auth_secret_arn" {
  value = aws_secretsmanager_secret.redis_auth.arn
}

output "origin_verify_secret_arn" {
  value = aws_secretsmanager_secret.origin_verify.arn
}

output "ssm_parameter_arns" {
  value = { for k, p in aws_ssm_parameter.app_config : k => p.arn }
}