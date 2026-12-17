data "aws_region" "current" {}

locals {
  metric_namespace      = "${var.name_prefix}/Application"
  redis_primary_node_id = "${var.redis_replication_group_id}-001"
  alarm_actions         = var.enable_alarms ? [aws_sns_topic.alerts_topic[0].arn] : []

  sqs_dashboard_widgets = var.sqs_queue_name != "" && var.sqs_dlq_name != "" ? [
    {
      type   = "metric"
      x      = 0
      y      = 24
      width  = 12
      height = 6
      properties = {
        title  = "SQS Outbox - Mensajes Enviados y Visibles"
        region = data.aws_region.current.region
        period = 60
        metrics = [
          ["AWS/SQS", "NumberOfMessagesSent", "QueueName", var.sqs_queue_name, { stat = "Sum", label = "Sent" }],
          [".", "NumberOfMessagesDeleted", ".", ".", { stat = "Sum", label = "Deleted" }],
          [".", "ApproximateNumberOfMessagesVisible", ".", ".", { stat = "Maximum", yAxis = "right", label = "Visible (Backlog)" }]
        ]
      }
    },
    {
      type   = "metric"
      x      = 12
      y      = 24
      width  = 12
      height = 6
      properties = {
        title  = "SQS Outbox - Edad del Mensaje y DLQ"
        region = data.aws_region.current.region
        period = 60
        metrics = [
          ["AWS/SQS", "ApproximateAgeOfOldestMessage", "QueueName", var.sqs_queue_name, { stat = "Maximum", label = "Oldest Age (s)" }],
          [".", "ApproximateNumberOfMessagesVisible", "QueueName", var.sqs_dlq_name, { stat = "Maximum", yAxis = "right", label = "DLQ Visible" }]
        ]
      }
    }
  ] : []
}

# SNS Topic para alertas
resource "aws_sns_topic" "alerts_topic" {
  count = var.enable_alarms ? 1 : 0

  name = "${var.name_prefix}-alerts"

  tags = {
    Name = "${var.name_prefix}-alerts"
  }
}

resource "aws_sns_topic_subscription" "alerts_email" {
  count = var.enable_alarms && var.alert_email != "" ? 1 : 0

  topic_arn = aws_sns_topic.alerts_topic[0].arn
  protocol  = "email"
  endpoint  = var.alert_email
}

# Metric Filters sobre logs de slog en ECS
resource "aws_cloudwatch_log_metric_filter" "api_error_logs" {
  count = var.enable_log_metric_filters ? 1 : 0

  name           = "${var.name_prefix}-api-error-logs"
  log_group_name = var.ecs_log_group_name
  pattern        = "\"ERROR\""

  metric_transformation {
    name          = "ApiErrorLogCount"
    namespace     = local.metric_namespace
    value         = "1"
    default_value = "0"
  }
}

resource "aws_cloudwatch_log_metric_filter" "outbox_circuit_open_logs" {
  count = var.enable_log_metric_filters ? 1 : 0

  name           = "${var.name_prefix}-outbox-circuit-open"
  log_group_name = var.ecs_log_group_name
  pattern        = "\"circuit open\""

  metric_transformation {
    name          = "OutboxCircuitOpenCount"
    namespace     = local.metric_namespace
    value         = "1"
    default_value = "0"
  }
}

# ALARMAS CORE (7) - Activas en staging y production
resource "aws_cloudwatch_metric_alarm" "alb_target_5xx" {
  count = var.enable_alarms ? 1 : 0

  alarm_name          = "${var.name_prefix}-alb-target-5xx"
  alarm_description   = "Errores HTTP 5xx devueltos por la API detras del ALB"
  namespace           = "AWS/ApplicationELB"
  metric_name         = "HTTPCode_Target_5XX_Count"
  statistic           = "Sum"
  period              = 60
  evaluation_periods  = 2
  threshold           = var.alb_5xx_threshold
  comparison_operator = "GreaterThanOrEqualToThreshold"
  treat_missing_data  = "notBreaching"

  dimensions = {
    LoadBalancer = var.alb_arn_suffix
    TargetGroup  = var.target_group_arn_suffix
  }

  alarm_actions = local.alarm_actions
  ok_actions    = local.alarm_actions
}

resource "aws_cloudwatch_metric_alarm" "alb_latency_p95" {
  count = var.enable_alarms ? 1 : 0

  alarm_name          = "${var.name_prefix}-alb-latency-p95"
  alarm_description   = "Latencia p95 del ALB por encima del SLA objetivo"
  namespace           = "AWS/ApplicationELB"
  metric_name         = "TargetResponseTime"
  extended_statistic  = "p95"
  period              = 60
  evaluation_periods  = 3
  threshold           = var.alb_p95_latency_seconds
  comparison_operator = "GreaterThanThreshold"
  treat_missing_data  = "notBreaching"

  dimensions = {
    LoadBalancer = var.alb_arn_suffix
    TargetGroup  = var.target_group_arn_suffix
  }

  alarm_actions = local.alarm_actions
  ok_actions    = local.alarm_actions
}

resource "aws_cloudwatch_metric_alarm" "alb_unhealthy_hosts" {
  count = var.enable_alarms ? 1 : 0

  alarm_name          = "${var.name_prefix}-alb-unhealthy-hosts"
  alarm_description   = "Al menos una tarea Fargate fallo el health check /health/ready"
  namespace           = "AWS/ApplicationELB"
  metric_name         = "UnHealthyHostCount"
  statistic           = "Maximum"
  period              = 60
  evaluation_periods  = 2
  threshold           = 1
  comparison_operator = "GreaterThanOrEqualToThreshold"
  treat_missing_data  = "notBreaching"

  dimensions = {
    LoadBalancer = var.alb_arn_suffix
    TargetGroup  = var.target_group_arn_suffix
  }

  alarm_actions = local.alarm_actions
  ok_actions    = local.alarm_actions
}

resource "aws_cloudwatch_metric_alarm" "ecs_high_cpu" {
  count = var.enable_alarms ? 1 : 0

  alarm_name          = "${var.name_prefix}-ecs-high-cpu"
  alarm_description   = "CPU promedio del servicio ECS Fargate sostenidamente alta"
  namespace           = "AWS/ECS"
  metric_name         = "CPUUtilization"
  statistic           = "Average"
  period              = 60
  evaluation_periods  = 3
  threshold           = var.ecs_cpu_threshold
  comparison_operator = "GreaterThanThreshold"
  treat_missing_data  = "notBreaching"

  dimensions = {
    ClusterName = var.ecs_cluster_name
    ServiceName = var.ecs_service_name
  }

  alarm_actions = local.alarm_actions
  ok_actions    = local.alarm_actions
}

resource "aws_cloudwatch_metric_alarm" "rds_high_cpu" {
  count = var.enable_alarms ? 1 : 0

  alarm_name          = "${var.name_prefix}-rds-high-cpu"
  alarm_description   = "CPU de RDS PostgreSQL por encima del umbral"
  namespace           = "AWS/RDS"
  metric_name         = "CPUUtilization"
  statistic           = "Average"
  period              = 300
  evaluation_periods  = 2
  threshold           = var.rds_cpu_threshold
  comparison_operator = "GreaterThanThreshold"
  treat_missing_data  = "notBreaching"

  dimensions = {
    DBInstanceIdentifier = var.rds_instance_id
  }

  alarm_actions = local.alarm_actions
  ok_actions    = local.alarm_actions
}

resource "aws_cloudwatch_metric_alarm" "rds_high_connections" {
  count = var.enable_alarms ? 1 : 0

  alarm_name          = "${var.name_prefix}-rds-high-connections"
  alarm_description   = "Conexiones activas a PostgreSQL acercandose al limite de la instancia"
  namespace           = "AWS/RDS"
  metric_name         = "DatabaseConnections"
  statistic           = "Maximum"
  period              = 60
  evaluation_periods  = 3
  threshold           = var.rds_connections_threshold
  comparison_operator = "GreaterThanOrEqualToThreshold"
  treat_missing_data  = "notBreaching"

  dimensions = {
    DBInstanceIdentifier = var.rds_instance_id
  }

  alarm_actions = local.alarm_actions
  ok_actions    = local.alarm_actions
}

resource "aws_cloudwatch_metric_alarm" "sqs_dlq_messages" {
  count = var.enable_alarms && var.sqs_dlq_name != "" ? 1 : 0

  alarm_name          = "${var.name_prefix}-sqs-dlq-messages"
  alarm_description   = "Hay mensajes visibles en la DLQ de eventos Outbox"
  namespace           = "AWS/SQS"
  metric_name         = "ApproximateNumberOfMessagesVisible"
  statistic           = "Maximum"
  period              = 60
  evaluation_periods  = 1
  threshold           = var.sqs_dlq_visible_threshold
  comparison_operator = "GreaterThanOrEqualToThreshold"
  treat_missing_data  = "notBreaching"

  dimensions = {
    QueueName = var.sqs_dlq_name
  }

  alarm_actions = local.alarm_actions
  ok_actions    = local.alarm_actions
}

# ALARMAS EXTENDIDAS (5) - Activadas con enable_extended_alarms = true (prod)
resource "aws_cloudwatch_metric_alarm" "ecs_high_memory" {
  count = var.enable_alarms && var.enable_extended_alarms ? 1 : 0

  alarm_name          = "${var.name_prefix}-ecs-high-memory"
  alarm_description   = "Memoria promedio del servicio ECS Fargate sostenidamente alta"
  namespace           = "AWS/ECS"
  metric_name         = "MemoryUtilization"
  statistic           = "Average"
  period              = 60
  evaluation_periods  = 3
  threshold           = var.ecs_memory_threshold
  comparison_operator = "GreaterThanThreshold"
  treat_missing_data  = "notBreaching"

  dimensions = {
    ClusterName = var.ecs_cluster_name
    ServiceName = var.ecs_service_name
  }

  alarm_actions = local.alarm_actions
  ok_actions    = local.alarm_actions
}

resource "aws_cloudwatch_metric_alarm" "rds_low_storage" {
  count = var.enable_alarms && var.enable_extended_alarms ? 1 : 0

  alarm_name          = "${var.name_prefix}-rds-low-storage"
  alarm_description   = "Espacio libre en disco de RDS PostgreSQL por debajo del minimo"
  namespace           = "AWS/RDS"
  metric_name         = "FreeStorageSpace"
  statistic           = "Minimum"
  period              = 300
  evaluation_periods  = 2
  threshold           = var.rds_low_storage_bytes
  comparison_operator = "LessThanThreshold"
  treat_missing_data  = "notBreaching"

  dimensions = {
    DBInstanceIdentifier = var.rds_instance_id
  }

  alarm_actions = local.alarm_actions
  ok_actions    = local.alarm_actions
}

resource "aws_cloudwatch_metric_alarm" "redis_high_cpu" {
  count = var.enable_alarms && var.enable_extended_alarms ? 1 : 0

  alarm_name          = "${var.name_prefix}-redis-high-cpu"
  alarm_description   = "EngineCPUUtilization del nodo primario de Redis alta"
  namespace           = "AWS/ElastiCache"
  metric_name         = "EngineCPUUtilization"
  statistic           = "Average"
  period              = 60
  evaluation_periods  = 3
  threshold           = var.redis_cpu_threshold
  comparison_operator = "GreaterThanThreshold"
  treat_missing_data  = "notBreaching"

  dimensions = {
    CacheClusterId = local.redis_primary_node_id
  }

  alarm_actions = local.alarm_actions
  ok_actions    = local.alarm_actions
}

resource "aws_cloudwatch_metric_alarm" "outbox_circuit_open" {
  count = var.enable_alarms && var.enable_extended_alarms && var.enable_log_metric_filters ? 1 : 0

  alarm_name          = "${var.name_prefix}-outbox-circuit-open"
  alarm_description   = "El circuit breaker del Outbox Worker se abrio al publicar eventos"
  namespace           = local.metric_namespace
  metric_name         = "OutboxCircuitOpenCount"
  statistic           = "Sum"
  period              = 60
  evaluation_periods  = 2
  threshold           = 1
  comparison_operator = "GreaterThanOrEqualToThreshold"
  treat_missing_data  = "notBreaching"

  alarm_actions = local.alarm_actions
  ok_actions    = local.alarm_actions
}

resource "aws_cloudwatch_metric_alarm" "sqs_oldest_message_age" {
  count = var.enable_alarms && var.enable_extended_alarms && var.sqs_queue_name != "" ? 1 : 0

  alarm_name          = "${var.name_prefix}-sqs-oldest-message-age"
  alarm_description   = "Mensajes envejeciendo en la cola principal de Outbox (consumidor lento o detenido)"
  namespace           = "AWS/SQS"
  metric_name         = "ApproximateAgeOfOldestMessage"
  statistic           = "Maximum"
  period              = 300
  evaluation_periods  = 2
  threshold           = var.sqs_oldest_message_age_seconds
  comparison_operator = "GreaterThanThreshold"
  treat_missing_data  = "notBreaching"

  dimensions = {
    QueueName = var.sqs_queue_name
  }

  alarm_actions = local.alarm_actions
  ok_actions    = local.alarm_actions
}

# DASHBOARD OPERATIVO UNIFICADO (ALB + ECS + LOGS + RDS + REDIS + SQS)
resource "aws_cloudwatch_dashboard" "operations_dashboard" {
  count = var.enable_dashboard ? 1 : 0

  dashboard_name = "${var.name_prefix}-operations"

  dashboard_body = jsonencode({
    widgets = concat([
      {
        type   = "metric"
        x      = 0
        y      = 0
        width  = 12
        height = 6
        properties = {
          title  = "ALB - Requests y Codigos HTTP (2xx / 4xx / 5xx)"
          region = data.aws_region.current.region
          stat   = "Sum"
          period = 60
          metrics = [
            ["AWS/ApplicationELB", "RequestCount", "LoadBalancer", var.alb_arn_suffix, { label = "Total Requests" }],
            [".", "HTTPCode_Target_2XX_Count", ".", ".", "TargetGroup", var.target_group_arn_suffix, { label = "2xx OK" }],
            [".", "HTTPCode_Target_4XX_Count", ".", ".", ".", ".", { label = "4xx (incl. 429)" }],
            [".", "HTTPCode_Target_5XX_Count", ".", ".", ".", ".", { label = "5xx Target" }],
            [".", "HTTPCode_ELB_5XX_Count", ".", ".", { label = "5xx ALB" }]
          ]
        }
      },
      {
        type   = "metric"
        x      = 12
        y      = 0
        width  = 12
        height = 6
        properties = {
          title  = "ALB - Latencia de Respuesta (p50 / p95 / p99)"
          region = data.aws_region.current.region
          period = 60
          yAxis  = { left = { label = "Segundos" } }
          metrics = [
            ["AWS/ApplicationELB", "TargetResponseTime", "LoadBalancer", var.alb_arn_suffix, "TargetGroup", var.target_group_arn_suffix, { stat = "p50", label = "p50" }],
            ["...", { stat = "p95", label = "p95" }],
            ["...", { stat = "p99", label = "p99" }]
          ]
        }
      },
      {
        type   = "metric"
        x      = 0
        y      = 6
        width  = 12
        height = 6
        properties = {
          title  = "ECS Fargate - CPU y Memoria (%)"
          region = data.aws_region.current.region
          stat   = "Average"
          period = 60
          yAxis  = { left = { min = 0, max = 100 } }
          metrics = [
            ["AWS/ECS", "CPUUtilization", "ClusterName", var.ecs_cluster_name, "ServiceName", var.ecs_service_name, { label = "CPU %" }],
            [".", "MemoryUtilization", ".", ".", ".", ".", { label = "Memory %" }]
          ]
        }
      },
      {
        type   = "metric"
        x      = 12
        y      = 6
        width  = 12
        height = 6
        properties = {
          title  = "Salud de Targets y Logs de Aplicacion"
          region = data.aws_region.current.region
          period = 60
          metrics = [
            ["AWS/ApplicationELB", "HealthyHostCount", "LoadBalancer", var.alb_arn_suffix, "TargetGroup", var.target_group_arn_suffix, { stat = "Average", label = "Healthy Tasks" }],
            [".", "UnHealthyHostCount", ".", ".", ".", ".", { stat = "Maximum", label = "Unhealthy Tasks" }],
            [local.metric_namespace, "ApiErrorLogCount", { stat = "Sum", label = "ERROR Logs" }],
            [local.metric_namespace, "OutboxCircuitOpenCount", { stat = "Sum", label = "Outbox Circuit Open" }]
          ]
        }
      },
      {
        type   = "metric"
        x      = 0
        y      = 12
        width  = 12
        height = 6
        properties = {
          title  = "RDS PostgreSQL - CPU (%) y Conexiones"
          region = data.aws_region.current.region
          period = 60
          metrics = [
            ["AWS/RDS", "CPUUtilization", "DBInstanceIdentifier", var.rds_instance_id, { stat = "Average", label = "CPU %" }],
            [".", "DatabaseConnections", ".", ".", { stat = "Maximum", yAxis = "right", label = "Connections" }]
          ]
        }
      },
      {
        type   = "metric"
        x      = 12
        y      = 12
        width  = 12
        height = 6
        properties = {
          title  = "RDS PostgreSQL - Memoria y Disco Libres (Bytes)"
          region = data.aws_region.current.region
          stat   = "Minimum"
          period = 300
          metrics = [
            ["AWS/RDS", "FreeableMemory", "DBInstanceIdentifier", var.rds_instance_id, { label = "Freeable Memory" }],
            [".", "FreeStorageSpace", ".", ".", { yAxis = "right", label = "Free Storage" }]
          ]
        }
      },
      {
        type   = "metric"
        x      = 0
        y      = 18
        width  = 12
        height = 6
        properties = {
          title  = "ElastiCache Redis - Engine CPU y Uso de Memoria (%)"
          region = data.aws_region.current.region
          stat   = "Average"
          period = 60
          yAxis  = { left = { min = 0, max = 100 } }
          metrics = [
            ["AWS/ElastiCache", "EngineCPUUtilization", "CacheClusterId", local.redis_primary_node_id, { label = "Engine CPU %" }],
            [".", "DatabaseMemoryUsagePercentage", ".", ".", { label = "Memory Usage %" }]
          ]
        }
      },
      {
        type   = "metric"
        x      = 12
        y      = 18
        width  = 12
        height = 6
        properties = {
          title  = "ElastiCache Redis - Hits, Misses y Evictions"
          region = data.aws_region.current.region
          stat   = "Sum"
          period = 60
          metrics = [
            ["AWS/ElastiCache", "CacheHits", "CacheClusterId", local.redis_primary_node_id, { label = "Hits" }],
            [".", "CacheMisses", ".", ".", { label = "Misses" }],
            [".", "Evictions", ".", ".", { label = "Evictions" }]
          ]
        }
      }
    ], local.sqs_dashboard_widgets)
  })
}