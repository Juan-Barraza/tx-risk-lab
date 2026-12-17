resource "random_password" "db_password" {
  length  = 28
  special = false
}

resource "random_password" "redis_auth_token" {
  length  = 32
  special = false
}

resource "random_password" "origin_verify" {
  length  = 32
  special = false
}

resource "aws_secretsmanager_secret" "db_credentials" {
  name                    = "${var.name_prefix}/db/credentials"
  description             = "Credenciales maestras de RDS PostgreSQL para tx-risk-api"
  recovery_window_in_days = var.recovery_window_in_days
}

resource "aws_secretsmanager_secret_version" "db_credentials" {
  secret_id = aws_secretsmanager_secret.db_credentials.id
  secret_string = jsonencode({
    username = var.db_username
    password = random_password.db_password.result
    dbname   = var.db_name
  })
}

resource "aws_secretsmanager_secret" "redis_auth" {
  name                    = "${var.name_prefix}/redis/auth"
  description             = "Auth token de ElastiCache Redis (usado cuando TLS está activo)"
  recovery_window_in_days = var.recovery_window_in_days
}

resource "aws_secretsmanager_secret_version" "redis_auth" {
  secret_id = aws_secretsmanager_secret.redis_auth.id
  secret_string = jsonencode({
    auth_token = random_password.redis_auth_token.result
  })
}

resource "aws_secretsmanager_secret" "origin_verify" {
  name                    = "${var.name_prefix}/edge/origin-verify"
  description             = "Valor secreto para el header X-Origin-Verify entre CloudFront y ALB"
  recovery_window_in_days = var.recovery_window_in_days
}

resource "aws_secretsmanager_secret_version" "origin_verify" {
  secret_id = aws_secretsmanager_secret.origin_verify.id
  secret_string = jsonencode({
    header_value = random_password.origin_verify.result
  })
}

resource "aws_ssm_parameter" "app_config" {
  for_each = var.app_config

  name  = "/${var.name_prefix}/app/${each.key}"
  type  = "String"
  value = each.value
}