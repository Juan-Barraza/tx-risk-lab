output "cluster_name" {
  value = aws_ecs_cluster.api_cluster.name
}

output "cluster_arn" {
  value = aws_ecs_cluster.api_cluster.arn
}

output "service_name" {
  value = aws_ecs_service.api_service.name
}

output "service_arn" {
  value = aws_ecs_service.api_service.arn
}

output "task_definition_family" {
  value = aws_ecs_task_definition.api_task.family
}

output "execution_role_arn" {
  value = aws_iam_role.ecs_execution_role.arn
}

output "task_role_arn" {
  value = aws_iam_role.ecs_task_role.arn
}

output "security_group_id" {
  value = aws_security_group.ecs_tasks_sg.id
}

output "log_group_name" {
  value = aws_cloudwatch_log_group.api_logs.name
}

output "log_group_arn" {
  value = aws_cloudwatch_log_group.api_logs.arn
}

output "task_family" {
  value = aws_ecs_task_definition.api_task.family
}

output "container_name" {
  value = var.container_name
}