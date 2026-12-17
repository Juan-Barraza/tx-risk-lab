output "dashboard_name" {
  value = var.enable_dashboard ? aws_cloudwatch_dashboard.operations_dashboard[0].dashboard_name : null
}

output "alerts_topic_arn" {
  value = var.enable_alarms ? aws_sns_topic.alerts_topic[0].arn : null
}