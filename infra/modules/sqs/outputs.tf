output "queue_url" {
  value = var.enable_sqs ? aws_sqs_queue.outbox_events[0].url : ""
}

output "queue_arn" {
  value = var.enable_sqs ? aws_sqs_queue.outbox_events[0].arn : ""
}

output "queue_name" {
  value = var.enable_sqs ? aws_sqs_queue.outbox_events[0].name : ""
}

output "dlq_url" {
  value = var.enable_sqs ? aws_sqs_queue.outbox_dlq[0].url : ""
}

output "dlq_arn" {
  value = var.enable_sqs ? aws_sqs_queue.outbox_dlq[0].arn : ""
}

output "dlq_name" {
  value = var.enable_sqs ? aws_sqs_queue.outbox_dlq[0].name : ""
}