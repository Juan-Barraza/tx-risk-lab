locals {
  create_webhook_proxy = var.enable_cicd && var.enable_webhook_proxy
}

data "aws_ssm_parameter" "al2023_ami" {
  count = var.enable_cicd ? 1 : 0
  name  = "/aws/service/ami-amazon-linux-latest/al2023-ami-kernel-default-${var.ami_architecture}"
}

# SECRETOS (Firma HMAC del webhook de GitHub - cero credenciales fijas)
resource "random_password" "github_webhook_secret" {
  count = local.create_webhook_proxy ? 1 : 0

  length  = 40
  special = false
}

resource "aws_secretsmanager_secret" "github_webhook_secret" {
  count = local.create_webhook_proxy ? 1 : 0

  name                    = "${var.name_prefix}/cicd/github-webhook-secret"
  description             = "Secreto HMAC-SHA256 para validar webhooks de GitHub en API Gateway/Lambda"
  recovery_window_in_days = var.secret_recovery_window_days

  tags = {
    Name = "${var.name_prefix}-github-webhook-secret"
  }
}

resource "aws_secretsmanager_secret_version" "github_webhook_secret_value" {
  count = local.create_webhook_proxy ? 1 : 0

  secret_id     = aws_secretsmanager_secret.github_webhook_secret[0].id
  secret_string = random_password.github_webhook_secret[0].result
}


# SECURITY GROUPS (EC2 privada sin puertos publicos + Lambda proxy)
resource "aws_security_group" "cicd_ec2_sg" {
  count = var.enable_cicd ? 1 : 0

  name        = "${var.name_prefix}-cicd-ec2-sg"
  description = "Security Group privado para EC2 de CI/CD (Jenkins/SonarQube); acceso admin solo via SSM"
  vpc_id      = var.vpc_id

  tags = {
    Name = "${var.name_prefix}-cicd-ec2-sg"
  }

  lifecycle {
    create_before_destroy = true
  }
}

resource "aws_vpc_security_group_egress_rule" "cicd_ec2_outbound" {
  count = var.enable_cicd ? 1 : 0

  security_group_id = aws_security_group.cicd_ec2_sg[0].id
  description       = "Salida via NAT para SSM, GitHub, ECR, Docker Hub y repos de paquetes"
  cidr_ipv4         = "0.0.0.0/0"
  ip_protocol       = "-1"
}

resource "aws_security_group" "webhook_lambda_sg" {
  count = local.create_webhook_proxy ? 1 : 0

  name        = "${var.name_prefix}-webhook-lambda-sg"
  description = "Security Group de la Lambda proxy que reenvia webhooks firmados a Jenkins"
  vpc_id      = var.vpc_id

  tags = {
    Name = "${var.name_prefix}-webhook-lambda-sg"
  }

  lifecycle {
    create_before_destroy = true
  }
}

resource "aws_vpc_security_group_egress_rule" "lambda_to_jenkins" {
  count = local.create_webhook_proxy ? 1 : 0

  security_group_id            = aws_security_group.webhook_lambda_sg[0].id
  description                  = "Reenvio HTTP privado hacia Jenkins /github-webhook/"
  referenced_security_group_id = aws_security_group.cicd_ec2_sg[0].id
  from_port                    = var.jenkins_port
  to_port                      = var.jenkins_port
  ip_protocol                  = "tcp"
}

resource "aws_vpc_security_group_egress_rule" "lambda_to_secrets_https" {
  count = local.create_webhook_proxy ? 1 : 0

  security_group_id = aws_security_group.webhook_lambda_sg[0].id
  description       = "HTTPS saliente via NAT para leer el secreto del webhook en Secrets Manager"
  cidr_ipv4         = "0.0.0.0/0"
  from_port         = 443
  to_port           = 443
  ip_protocol       = "tcp"
}

resource "aws_vpc_security_group_ingress_rule" "cicd_from_lambda_jenkins" {
  count = local.create_webhook_proxy ? 1 : 0

  security_group_id            = aws_security_group.cicd_ec2_sg[0].id
  description                  = "Trafico HTTP al puerto de Jenkins solo desde la Lambda proxy"
  referenced_security_group_id = aws_security_group.webhook_lambda_sg[0].id
  from_port                    = var.jenkins_port
  to_port                      = var.jenkins_port
  ip_protocol                  = "tcp"
}

resource "aws_vpc_security_group_ingress_rule" "rds_from_cicd_migrations" {
  count = var.enable_cicd && var.enable_rds_migrations_access && var.rds_security_group_id != "" ? 1 : 0

  security_group_id            = var.rds_security_group_id
  description                  = "Migraciones SQL desde la EC2 de CI/CD"
  referenced_security_group_id = aws_security_group.cicd_ec2_sg[0].id
  from_port                    = var.rds_port
  to_port                      = var.rds_port
  ip_protocol                  = "tcp"
}

# IAM EC2 CI/CD (SSM + minimo privilegio sobre ECR, ECS y PassRole)
resource "aws_iam_role" "cicd_instance_role" {
  count = var.enable_cicd ? 1 : 0

  name = "${var.name_prefix}-cicd-ec2-role"

  assume_role_policy = jsonencode({
    Version = "2012-10-17"
    Statement = [
      {
        Effect    = "Allow"
        Principal = { Service = "ec2.amazonaws.com" }
        Action    = "sts:AssumeRole"
      }
    ]
  })
}

resource "aws_iam_role_policy_attachment" "cicd_ssm_managed" {
  count = var.enable_cicd ? 1 : 0

  role       = aws_iam_role.cicd_instance_role[0].name
  policy_arn = "arn:aws:iam::aws:policy/AmazonSSMManagedInstanceCore"
}

resource "aws_iam_role_policy" "cicd_deploy_policy" {
  count = var.enable_cicd ? 1 : 0

  name = "${var.name_prefix}-cicd-deploy-policy"
  role = aws_iam_role.cicd_instance_role[0].id

  policy = jsonencode({
    Version = "2012-10-17"
    Statement = concat(
      [
        {
          Sid      = "EcrAuthToken"
          Effect   = "Allow"
          Action   = ["ecr:GetAuthorizationToken"]
          Resource = "*"
        },
        {
          Sid    = "EcrPushPullApiRepo"
          Effect = "Allow"
          Action = [
            "ecr:BatchCheckLayerAvailability",
            "ecr:CompleteLayerUpload",
            "ecr:GetDownloadUrlForLayer",
            "ecr:BatchGetImage",
            "ecr:InitiateLayerUpload",
            "ecr:PutImage",
            "ecr:UploadLayerPart",
            "ecr:DescribeImages"
          ]
          Resource = var.ecr_repository_arn
        },
        {
          Sid    = "EcsTaskDefinitionLifecycle"
          Effect = "Allow"
          Action = [
            "ecs:RegisterTaskDefinition",
            "ecs:DescribeTaskDefinition",
            "ecs:ListTaskDefinitions"
          ]
          Resource = "*"
        },
        {
          Sid    = "EcsUpdateAllowedServices"
          Effect = "Allow"
          Action = [
            "ecs:UpdateService",
            "ecs:DescribeServices"
          ]
          Resource = var.ecs_service_arns
        },
        {
          Sid      = "PassOnlyEcsTaskRoles"
          Effect   = "Allow"
          Action   = ["iam:PassRole"]
          Resource = var.ecs_pass_role_arns
          Condition = {
            StringEquals = {
              "iam:PassedToService" = "ecs-tasks.amazonaws.com"
            }
          }
        }
      ],
        length(var.migration_secret_arns) > 0 ? [
        {
          Sid      = "ReadMigrationSecrets"
          Effect   = "Allow"
          Action   = ["secretsmanager:GetSecretValue"]
          Resource = var.migration_secret_arns
        }
      ] : []
    )
  })
}

resource "aws_iam_instance_profile" "cicd_instance_profile" {
  count = var.enable_cicd ? 1 : 0

  name = "${var.name_prefix}-cicd-instance-profile"
  role = aws_iam_role.cicd_instance_role[0].name
}

# EC2 CI/CD (Subred privada, IMDSv2 obligatorio, EBS gp3 cifrado, swap + Docker)

resource "aws_instance" "cicd_server" {
  count = var.enable_cicd ? 1 : 0

  ami                         = data.aws_ssm_parameter.al2023_ami[0].value
  instance_type               = var.instance_type
  subnet_id                   = var.private_subnet_ids[0]
  vpc_security_group_ids      = [aws_security_group.cicd_ec2_sg[0].id]
  iam_instance_profile        = aws_iam_instance_profile.cicd_instance_profile[0].name
  associate_public_ip_address = false
  user_data_replace_on_change = false

  metadata_options {
    http_endpoint = "enabled"
    http_tokens   = "required"
  }

  root_block_device {
    volume_size = var.root_volume_size_gb
    volume_type = "gp3"
    encrypted   = true
  }

  user_data = replace(templatefile("${path.module}/scripts/user_data.sh", {
    jenkins_image    = var.jenkins_image
    jenkins_port     = var.jenkins_port
    sonarqube_port   = var.sonarqube_port
    enable_sonarqube = var.enable_sonarqube
    aws_region               = var.aws_region
    ecr_repository_name      = var.ecr_repository_name
    ecs_container_name       = var.ecs_container_name
    ecs_staging_cluster_name = var.ecs_staging_cluster_name
    ecs_staging_service_name = var.ecs_staging_service_name
    ecs_staging_task_family  = var.ecs_staging_task_family
    ecs_prod_cluster_name    = var.ecs_prod_cluster_name
    ecs_prod_service_name    = var.ecs_prod_service_name
    ecs_prod_task_family     = var.ecs_prod_task_family
  }), "\r\n", "\n")

  tags = {
    Name = "${var.name_prefix}-cicd-server"
  }
}


# WEBHOOK PROXY (API Gateway HTTP API -> Lambda en VPC -> Jenkins privado)
data "archive_file" "webhook_proxy_zip" {
  count = local.create_webhook_proxy ? 1 : 0

  type        = "zip"
  source_file = "${path.module}/lambda/webhook_proxy.py"
  output_path = "${path.module}/.build/webhook_proxy.zip"
}

resource "aws_cloudwatch_log_group" "webhook_lambda_logs" {
  count = local.create_webhook_proxy ? 1 : 0

  name              = "/aws/lambda/${var.name_prefix}-github-webhook-proxy"
  retention_in_days = var.log_retention_days

  tags = {
    Name = "${var.name_prefix}-webhook-lambda-logs"
  }
}

resource "aws_cloudwatch_log_group" "webhook_api_logs" {
  count = local.create_webhook_proxy ? 1 : 0

  name              = "/aws/apigateway/${var.name_prefix}-github-webhook"
  retention_in_days = var.log_retention_days

  tags = {
    Name = "${var.name_prefix}-webhook-api-logs"
  }
}

resource "aws_iam_role" "webhook_lambda_role" {
  count = local.create_webhook_proxy ? 1 : 0

  name = "${var.name_prefix}-webhook-lambda-role"

  assume_role_policy = jsonencode({
    Version = "2012-10-17"
    Statement = [
      {
        Effect    = "Allow"
        Principal = { Service = "lambda.amazonaws.com" }
        Action    = "sts:AssumeRole"
      }
    ]
  })
}

resource "aws_iam_role_policy_attachment" "webhook_lambda_vpc_exec" {
  count = local.create_webhook_proxy ? 1 : 0

  role       = aws_iam_role.webhook_lambda_role[0].name
  policy_arn = "arn:aws:iam::aws:policy/service-role/AWSLambdaVPCAccessExecutionRole"
}

resource "aws_iam_role_policy" "webhook_lambda_secret_read" {
  count = local.create_webhook_proxy ? 1 : 0

  name = "${var.name_prefix}-webhook-lambda-secret"
  role = aws_iam_role.webhook_lambda_role[0].id

  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [
      {
        Sid      = "ReadGitHubWebhookSecret"
        Effect   = "Allow"
        Action   = ["secretsmanager:GetSecretValue"]
        Resource = aws_secretsmanager_secret.github_webhook_secret[0].arn
      }
    ]
  })
}

resource "aws_lambda_function" "webhook_proxy" {
  count = local.create_webhook_proxy ? 1 : 0

  function_name    = "${var.name_prefix}-github-webhook-proxy"
  role             = aws_iam_role.webhook_lambda_role[0].arn
  runtime          = var.lambda_runtime
  handler          = "webhook_proxy.lambda_handler"
  filename         = data.archive_file.webhook_proxy_zip[0].output_path
  source_code_hash = data.archive_file.webhook_proxy_zip[0].output_base64sha256
  timeout          = 15
  memory_size      = 128

  vpc_config {
    subnet_ids         = var.private_subnet_ids
    security_group_ids = [aws_security_group.webhook_lambda_sg[0].id]
  }

  environment {
    variables = {
      JENKINS_PRIVATE_IP = aws_instance.cicd_server[0].private_ip
      JENKINS_PORT       = tostring(var.jenkins_port)
      WEBHOOK_SECRET_ARN = aws_secretsmanager_secret.github_webhook_secret[0].arn
    }
  }

  depends_on = [
    aws_cloudwatch_log_group.webhook_lambda_logs,
    aws_iam_role_policy_attachment.webhook_lambda_vpc_exec
  ]

  tags = {
    Name = "${var.name_prefix}-github-webhook-proxy"
  }
}

resource "aws_apigatewayv2_api" "github_webhook_api" {
  count = local.create_webhook_proxy ? 1 : 0

  name          = "${var.name_prefix}-github-webhook-api"
  protocol_type = "HTTP"
  description   = "Endpoint HTTPS publico exclusivo para webhooks firmados de GitHub"

  tags = {
    Name = "${var.name_prefix}-github-webhook-api"
  }
}

resource "aws_apigatewayv2_integration" "webhook_lambda_integration" {
  count = local.create_webhook_proxy ? 1 : 0

  api_id                 = aws_apigatewayv2_api.github_webhook_api[0].id
  integration_type       = "AWS_PROXY"
  integration_uri        = aws_lambda_function.webhook_proxy[0].invoke_arn
  payload_format_version = "2.0"
  timeout_milliseconds   = 10000
}

resource "aws_apigatewayv2_route" "github_webhook_route" {
  count = local.create_webhook_proxy ? 1 : 0

  api_id    = aws_apigatewayv2_api.github_webhook_api[0].id
  route_key = "POST /github-webhook"
  target    = "integrations/${aws_apigatewayv2_integration.webhook_lambda_integration[0].id}"
}

resource "aws_apigatewayv2_stage" "webhook_default_stage" {
  count = local.create_webhook_proxy ? 1 : 0

  api_id      = aws_apigatewayv2_api.github_webhook_api[0].id
  name        = "$default"
  auto_deploy = true

  default_route_settings {
    throttling_burst_limit = 10
    throttling_rate_limit  = 5
  }

  access_log_settings {
    destination_arn = aws_cloudwatch_log_group.webhook_api_logs[0].arn
    format = jsonencode({
      requestId               = "$context.requestId"
      sourceIp                = "$context.identity.sourceIp"
      requestTime             = "$context.requestTime"
      httpMethod              = "$context.httpMethod"
      routeKey                = "$context.routeKey"
      status                  = "$context.status"
      responseLength          = "$context.responseLength"
      integrationErrorMessage = "$context.integrationErrorMessage"
    })
  }
}

resource "aws_lambda_permission" "allow_apigateway_invoke" {
  count = local.create_webhook_proxy ? 1 : 0

  statement_id  = "AllowExecutionFromApiGateway"
  action        = "lambda:InvokeFunction"
  function_name = aws_lambda_function.webhook_proxy[0].function_name
  principal     = "apigateway.amazonaws.com"
  source_arn    = "${aws_apigatewayv2_api.github_webhook_api[0].execution_arn}/*/POST/github-webhook"
}