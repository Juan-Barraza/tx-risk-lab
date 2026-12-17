output "instance_id" {
  value = var.enable_cicd ? aws_instance.cicd_server[0].id : null
}

output "private_ip" {
  value = var.enable_cicd ? aws_instance.cicd_server[0].private_ip : null
}

output "security_group_id" {
  value = var.enable_cicd ? aws_security_group.cicd_ec2_sg[0].id : null
}

output "github_webhook_url" {
  value = local.create_webhook_proxy ? "${aws_apigatewayv2_api.github_webhook_api[0].api_endpoint}/github-webhook/" : null
}

output "github_webhook_secret_arn" {
  value = local.create_webhook_proxy ? aws_secretsmanager_secret.github_webhook_secret[0].arn : null
}