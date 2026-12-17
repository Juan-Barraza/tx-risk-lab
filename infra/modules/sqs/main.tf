locals {
  queue_suffix    = var.fifo_queue ? ".fifo" : ""
  main_queue_name = "${var.name_prefix}-outbox-events${local.queue_suffix}"
  dlq_name        = "${var.name_prefix}-outbox-events-dlq${local.queue_suffix}"
}

#  Dead-Letter Queue (DLQ)
resource "aws_sqs_queue" "outbox_dlq" {
  count = var.enable_sqs ? 1 : 0

  name                        = local.dlq_name
  fifo_queue                  = var.fifo_queue
  content_based_deduplication = var.fifo_queue ? false : null
  deduplication_scope         = var.fifo_queue && var.fifo_high_throughput ? "messageGroup" : null
  fifo_throughput_limit       = var.fifo_queue && var.fifo_high_throughput ? "perMessageGroupId" : null
  message_retention_seconds   = var.dlq_message_retention_seconds
  sqs_managed_sse_enabled     = true

  tags = {
    Name = local.dlq_name
    Role = "outbox-dlq"
  }
}

#  Cola principal de eventos Outbox
resource "aws_sqs_queue" "outbox_events" {
  count = var.enable_sqs ? 1 : 0

  name                        = local.main_queue_name
  fifo_queue                  = var.fifo_queue
  content_based_deduplication = var.fifo_queue ? false : null
  deduplication_scope         = var.fifo_queue && var.fifo_high_throughput ? "messageGroup" : null
  fifo_throughput_limit       = var.fifo_queue && var.fifo_high_throughput ? "perMessageGroupId" : null
  visibility_timeout_seconds  = var.visibility_timeout_seconds
  message_retention_seconds   = var.message_retention_seconds
  sqs_managed_sse_enabled     = true

  redrive_policy = jsonencode({
    deadLetterTargetArn = aws_sqs_queue.outbox_dlq[0].arn
    maxReceiveCount     = var.max_receive_count
  })

  tags = {
    Name = local.main_queue_name
    Role = "outbox-events"
  }
}

#  Solo la cola principal puede redirigir mensajes hacia esta DLQ
resource "aws_sqs_queue_redrive_allow_policy" "outbox_dlq_allow" {
  count = var.enable_sqs ? 1 : 0

  queue_url = aws_sqs_queue.outbox_dlq[0].id

  redrive_allow_policy = jsonencode({
    redrivePermission = "byQueue"
    sourceQueueArns   = [aws_sqs_queue.outbox_events[0].arn]
  })
}

# Enforce TLS (bloquea trafico sin HTTPS hacia las colas)
resource "aws_sqs_queue_policy" "outbox_events_tls_only" {
  count = var.enable_sqs ? 1 : 0

  queue_url = aws_sqs_queue.outbox_events[0].id

  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [
      {
        Sid       = "DenyInsecureTransport"
        Effect    = "Deny"
        Principal = "*"
        Action    = "sqs:*"
        Resource  = aws_sqs_queue.outbox_events[0].arn
        Condition = {
          Bool = {
            "aws:SecureTransport" = "false"
          }
        }
      }
    ]
  })
}

resource "aws_sqs_queue_policy" "outbox_dlq_tls_only" {
  count = var.enable_sqs ? 1 : 0

  queue_url = aws_sqs_queue.outbox_dlq[0].id

  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [
      {
        Sid       = "DenyInsecureTransport"
        Effect    = "Deny"
        Principal = "*"
        Action    = "sqs:*"
        Resource  = aws_sqs_queue.outbox_dlq[0].arn
        Condition = {
          Bool = {
            "aws:SecureTransport" = "false"
          }
        }
      }
    ]
  })
}