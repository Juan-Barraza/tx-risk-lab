data "aws_region" "current" {}

locals {
  base_environment = {
    GIN_MODE             = "release"
    APP_ENV              = var.app_env
    PORT                 = tostring(var.container_port)
    AWS_REGION           = data.aws_region.current.region
    DB_HOST              = var.rds_host
    DB_PORT              = tostring(var.rds_port)
    REDIS_HOST           = var.redis_host
    REDIS_PORT           = tostring(var.redis_port)
    OUTBOX_PUBLISHER     = var.outbox_publisher
    OUTBOX_SQS_QUEUE_URL = var.outbox_sqs_queue_url
    OUTBOX_WEBHOOK_URL   = var.outbox_webhook_url
  }

  merged_environment = [
    for key, val in merge(local.base_environment, var.extra_environment) : {
      name  = key
      value = val
    }
  ]

  secret_arns = compact([
    var.db_credentials_secret_arn,
      var.enable_redis_tls ? var.redis_auth_secret_arn : ""
  ])

  db_secrets = [
    {
      name      = "DB_USER"
      valueFrom = "${var.db_credentials_secret_arn}:username::"
    },
    {
      name      = "DB_PASSWORD"
      valueFrom = "${var.db_credentials_secret_arn}:password::"
    },
    {
      name      = "DB_NAME"
      valueFrom = "${var.db_credentials_secret_arn}:dbname::"
    }
  ]

  redis_secrets = var.enable_redis_tls ? [
    {
      name      = "REDIS_PASSWORD"
      valueFrom = "${var.redis_auth_secret_arn}:auth_token::"
    }
  ] : []

  ssm_secrets = [
    for key, arn in var.ssm_parameter_arns : {
      name      = upper(key)
      valueFrom = arn
    }
  ]

  container_secrets = concat(local.db_secrets, local.redis_secrets, local.ssm_secrets)
}

# --- CloudWatch Logs ---
resource "aws_cloudwatch_log_group" "api_logs" {
  name              = "/ecs/${var.name_prefix}-api"
  retention_in_days = var.log_retention_days

  tags = {
    Name = "${var.name_prefix}-api-logs"
  }
}

# --- Security Groups y reglas desacopladas (ALB <-> ECS -> RDS / Redis) ---
resource "aws_security_group" "ecs_tasks_sg" {
  name        = "${var.name_prefix}-ecs-tasks-sg"
  description = "Security Group de las tareas Fargate de tx-risk-api"
  vpc_id      = var.vpc_id

  tags = {
    Name = "${var.name_prefix}-ecs-tasks-sg"
  }

  lifecycle {
    create_before_destroy = true
  }
}

resource "aws_vpc_security_group_ingress_rule" "ecs_from_alb_ingress" {
  security_group_id            = aws_security_group.ecs_tasks_sg.id
  description                  = "Trafico HTTP solo desde el ALB"
  referenced_security_group_id = var.alb_security_group_id
  from_port                    = var.container_port
  to_port                      = var.container_port
  ip_protocol                  = "tcp"
}

resource "aws_vpc_security_group_egress_rule" "alb_to_ecs_egress" {
  security_group_id            = var.alb_security_group_id
  description                  = "Salida del ALB hacia tareas ECS"
  referenced_security_group_id = aws_security_group.ecs_tasks_sg.id
  from_port                    = var.container_port
  to_port                      = var.container_port
  ip_protocol                  = "tcp"
}

resource "aws_vpc_security_group_egress_rule" "ecs_tasks_outbound" {
  security_group_id = aws_security_group.ecs_tasks_sg.id
  description       = "Salida HTTPS/DB/Redis/SSM/ECR/SQS via NAT y S3 Endpoint"
  cidr_ipv4         = "0.0.0.0/0"
  ip_protocol       = "-1"
}

resource "aws_vpc_security_group_ingress_rule" "rds_from_ecs_ingress" {
  security_group_id            = var.rds_security_group_id
  description                  = "PostgreSQL solo desde tareas ECS"
  referenced_security_group_id = aws_security_group.ecs_tasks_sg.id
  from_port                    = var.rds_port
  to_port                      = var.rds_port
  ip_protocol                  = "tcp"
}

resource "aws_vpc_security_group_ingress_rule" "redis_from_ecs_ingress" {
  security_group_id            = var.redis_security_group_id
  description                  = "Redis solo desde tareas ECS"
  referenced_security_group_id = aws_security_group.ecs_tasks_sg.id
  from_port                    = var.redis_port
  to_port                      = var.redis_port
  ip_protocol                  = "tcp"
}

# --- IAM Execution Role (ECR pull, CloudWatch Logs, lectura de secretos al arrancar) ---
resource "aws_iam_role" "ecs_execution_role" {
  name = "${var.name_prefix}-ecs-exec-role"

  assume_role_policy = jsonencode({
    Version = "2012-10-17"
    Statement = [
      {
        Effect    = "Allow"
        Principal = { Service = "ecs-tasks.amazonaws.com" }
        Action    = "sts:AssumeRole"
      }
    ]
  })
}

resource "aws_iam_role_policy_attachment" "ecs_execution_managed" {
  role       = aws_iam_role.ecs_execution_role.name
  policy_arn = "arn:aws:iam::aws:policy/service-role/AmazonECSTaskExecutionRolePolicy"
}

resource "aws_iam_role_policy" "ecs_execution_secrets" {
  name = "${var.name_prefix}-ecs-secrets-policy"
  role = aws_iam_role.ecs_execution_role.id

  policy = jsonencode({
    Version = "2012-10-17"
    Statement = concat(
      [
        {
          Sid      = "ReadSecretsManager"
          Effect   = "Allow"
          Action   = ["secretsmanager:GetSecretValue"]
          Resource = local.secret_arns
        }
      ],
        length(var.ssm_parameter_arns) > 0 ? [
        {
          Sid      = "ReadSsmParameters"
          Effect   = "Allow"
          Action   = ["ssm:GetParameters"]
          Resource = values(var.ssm_parameter_arns)
        }
      ] : []
    )
  })
}

# --- IAM Task Role (permisos de runtime: SSM Exec + SQS Outbox) ---
resource "aws_iam_role" "ecs_task_role" {
  name = "${var.name_prefix}-ecs-task-role"

  assume_role_policy = jsonencode({
    Version = "2012-10-17"
    Statement = [
      {
        Effect    = "Allow"
        Principal = { Service = "ecs-tasks.amazonaws.com" }
        Action    = "sts:AssumeRole"
      }
    ]
  })
}

resource "aws_iam_role_policy" "ecs_task_ssm_exec" {
  count = var.enable_execute_command ? 1 : 0

  name = "${var.name_prefix}-ecs-ssm-exec"
  role = aws_iam_role.ecs_task_role.id

  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [
      {
        Sid    = "AllowSsmExecuteCommand"
        Effect = "Allow"
        Action = [
          "ssmmessages:CreateControlChannel",
          "ssmmessages:CreateDataChannel",
          "ssmmessages:OpenControlChannel",
          "ssmmessages:OpenDataChannel"
        ]
        Resource = "*"
      }
    ]
  })
}

resource "aws_iam_role_policy" "ecs_task_sqs_publish" {
  count = var.outbox_sqs_queue_arn != "" ? 1 : 0

  name = "${var.name_prefix}-ecs-task-sqs-publish"
  role = aws_iam_role.ecs_task_role.id

  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [
      {
        Sid      = "AllowOutboxSendMessage"
        Effect   = "Allow"
        Action   = ["sqs:SendMessage"]
        Resource = var.outbox_sqs_queue_arn
      }
    ]
  })
}

# --- ECS Cluster, Task Definition y Service ---
resource "aws_ecs_cluster" "api_cluster" {
  name = "${var.name_prefix}-cluster"

  setting {
    name  = "containerInsights"
    value = var.enable_container_insights ? "enabled" : "disabled"
  }

  configuration {
    execute_command_configuration {
      logging = "DEFAULT"
    }
  }

  tags = {
    Name = "${var.name_prefix}-cluster"
  }
}

resource "aws_ecs_task_definition" "api_task" {
  family                   = "${var.name_prefix}-api"
  network_mode             = "awsvpc"
  requires_compatibilities = ["FARGATE"]
  cpu                      = tostring(var.task_cpu)
  memory                   = tostring(var.task_memory)
  execution_role_arn       = aws_iam_role.ecs_execution_role.arn
  task_role_arn            = aws_iam_role.ecs_task_role.arn

  container_definitions = jsonencode([
    {
      name      = var.container_name
      image     = "${var.ecr_repository_url}:${var.image_tag}"
      essential = true

      portMappings = [
        {
          containerPort = var.container_port
          hostPort      = var.container_port
          protocol      = "tcp"
        }
      ]

      environment = local.merged_environment
      secrets     = local.container_secrets

      linuxParameters = {
        initProcessEnabled = var.enable_execute_command
      }

      logConfiguration = {
        logDriver = "awslogs"
        options = {
          awslogs-group         = aws_cloudwatch_log_group.api_logs.name
          awslogs-region        = data.aws_region.current.region
          awslogs-stream-prefix = "ecs"
        }
      }
    }
  ])

  tags = {
    Name = "${var.name_prefix}-api-task"
  }
}

resource "aws_ecs_service" "api_service" {
  name                              = "${var.name_prefix}-api-service"
  cluster                           = aws_ecs_cluster.api_cluster.id
  task_definition                   = aws_ecs_task_definition.api_task.arn
  desired_count                     = var.desired_count
  launch_type                       = "FARGATE"
  enable_execute_command            = var.enable_execute_command
  health_check_grace_period_seconds = 60

  deployment_circuit_breaker {
    enable   = true
    rollback = true
  }

  network_configuration {
    subnets          = var.private_subnet_ids
    security_groups  = [aws_security_group.ecs_tasks_sg.id]
    assign_public_ip = false
  }

  load_balancer {
    target_group_arn = var.target_group_arn
    container_name   = var.container_name
    container_port   = var.container_port
  }

  # Evita que terraform apply revierta el escalado automatico.
  # Cuando Jenkins empiece a desplegar tags <git-sha>, evalua agregar task_definition aqui.
  lifecycle {
    ignore_changes = [desired_count]
  }

  depends_on = [
    aws_vpc_security_group_ingress_rule.ecs_from_alb_ingress,
    aws_vpc_security_group_egress_rule.alb_to_ecs_egress
  ]

  tags = {
    Name = "${var.name_prefix}-api-service"
  }
}

# --- Auto Scaling ---
resource "aws_appautoscaling_target" "api_scaling_target" {
  max_capacity       = var.max_capacity
  min_capacity       = var.min_capacity
  resource_id        = "service/${aws_ecs_cluster.api_cluster.name}/${aws_ecs_service.api_service.name}"
  scalable_dimension = "ecs:service:DesiredCount"
  service_namespace  = "ecs"
}

resource "aws_appautoscaling_policy" "api_cpu_scaling" {
  name               = "${var.name_prefix}-cpu-scaling"
  policy_type        = "TargetTrackingScaling"
  resource_id        = aws_appautoscaling_target.api_scaling_target.resource_id
  scalable_dimension = aws_appautoscaling_target.api_scaling_target.scalable_dimension
  service_namespace  = aws_appautoscaling_target.api_scaling_target.service_namespace

  target_tracking_scaling_policy_configuration {
    target_value       = var.cpu_scaling_target
    scale_in_cooldown  = 180
    scale_out_cooldown = 60

    predefined_metric_specification {
      predefined_metric_type = "ECSServiceAverageCPUUtilization"
    }
  }
}

resource "aws_appautoscaling_policy" "api_request_scaling" {
  count = var.enable_request_count_scaling ? 1 : 0

  name               = "${var.name_prefix}-req-scaling"
  policy_type        = "TargetTrackingScaling"
  resource_id        = aws_appautoscaling_target.api_scaling_target.resource_id
  scalable_dimension = aws_appautoscaling_target.api_scaling_target.scalable_dimension
  service_namespace  = aws_appautoscaling_target.api_scaling_target.service_namespace

  target_tracking_scaling_policy_configuration {
    target_value       = var.requests_per_target
    scale_in_cooldown  = 180
    scale_out_cooldown = 60

    predefined_metric_specification {
      predefined_metric_type = "ALBRequestCountPerTarget"
      resource_label         = "${var.alb_arn_suffix}/${var.target_group_arn_suffix}"
    }
  }
}