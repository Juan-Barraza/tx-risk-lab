locals {
  use_https = var.alb_certificate_arn != ""
}

data "aws_ec2_managed_prefix_list" "cloudfront_origin_facing" {
  count = var.restrict_to_cloudfront_prefix_list ? 1 : 0
  name  = "com.amazonaws.global.cloudfront.origin-facing"
}

resource "aws_security_group" "alb_security_group" {
  name        = "${var.name_prefix}-alb-sg"
  description = "Security Group del Application Load Balancer"
  vpc_id      = var.vpc_id

  tags = {
    Name = "${var.name_prefix}-alb-sg"
  }

  lifecycle {
    create_before_destroy = true
  }
}

resource "aws_vpc_security_group_ingress_rule" "alb_http_from_cloudfront" {
  count = var.restrict_to_cloudfront_prefix_list && !local.use_https ? 1 : 0

  security_group_id = aws_security_group.alb_security_group.id
  description       = "HTTP solo desde servidores CloudFront"
  prefix_list_id    = data.aws_ec2_managed_prefix_list.cloudfront_origin_facing[0].id
  from_port         = 80
  to_port           = 80
  ip_protocol       = "tcp"
}

resource "aws_vpc_security_group_ingress_rule" "alb_https_from_cloudfront" {
  count = var.restrict_to_cloudfront_prefix_list && local.use_https ? 1 : 0

  security_group_id = aws_security_group.alb_security_group.id
  description       = "HTTPS solo desde servidores CloudFront"
  prefix_list_id    = data.aws_ec2_managed_prefix_list.cloudfront_origin_facing[0].id
  from_port         = 443
  to_port           = 443
  ip_protocol       = "tcp"
}

resource "aws_vpc_security_group_ingress_rule" "alb_http_open" {
  count = !var.restrict_to_cloudfront_prefix_list && !local.use_https ? 1 : 0

  security_group_id = aws_security_group.alb_security_group.id
  description       = "HTTP abierto (protegido por header X-Origin-Verify)"
  cidr_ipv4         = "0.0.0.0/0"
  from_port         = 80
  to_port           = 80
  ip_protocol       = "tcp"
}

resource "aws_vpc_security_group_ingress_rule" "alb_https_open" {
  count = !var.restrict_to_cloudfront_prefix_list && local.use_https ? 1 : 0

  security_group_id = aws_security_group.alb_security_group.id
  description       = "HTTPS abierto (protegido por header X-Origin-Verify)"
  cidr_ipv4         = "0.0.0.0/0"
  from_port         = 443
  to_port           = 443
  ip_protocol       = "tcp"
}

resource "aws_lb" "app_alb" {
  name                       = "${var.name_prefix}-alb"
  internal                   = false
  load_balancer_type         = "application"
  security_groups            = [aws_security_group.alb_security_group.id]
  subnets                    = var.public_subnet_ids
  enable_deletion_protection = var.enable_deletion_protection
  drop_invalid_header_fields = true

  tags = {
    Name = "${var.name_prefix}-alb"
  }
}

resource "aws_lb_target_group" "api_target_group" {
  name                 = "${var.name_prefix}-api-tg"
  port                 = var.target_port
  protocol             = "HTTP"
  vpc_id               = var.vpc_id
  target_type          = "ip"
  deregistration_delay = 30

  health_check {
    enabled             = true
    path                = var.health_check_path
    protocol            = "HTTP"
    matcher             = "200"
    interval            = 30
    timeout             = 5
    healthy_threshold   = 2
    unhealthy_threshold = 3
  }

  tags = {
    Name = "${var.name_prefix}-api-tg"
  }
}

resource "aws_lb_listener" "http_listener" {
  count = local.use_https ? 0 : 1

  load_balancer_arn = aws_lb.app_alb.arn
  port              = 80
  protocol          = "HTTP"

  default_action {
    type = "fixed-response"

    fixed_response {
      content_type = "application/json"
      message_body = "{\"error\":\"forbidden\"}"
      status_code  = "403"
    }
  }
}

resource "aws_lb_listener" "https_listener" {
  count = local.use_https ? 1 : 0

  load_balancer_arn = aws_lb.app_alb.arn
  port              = 443
  protocol          = "HTTPS"
  ssl_policy        = "ELBSecurityPolicy-TLS13-1-2-2021-06"
  certificate_arn   = var.alb_certificate_arn

  default_action {
    type = "fixed-response"

    fixed_response {
      content_type = "application/json"
      message_body = "{\"error\":\"forbidden\"}"
      status_code  = "403"
    }
  }
}

resource "aws_lb_listener_rule" "verify_origin_header" {
  listener_arn = local.use_https ? aws_lb_listener.https_listener[0].arn : aws_lb_listener.http_listener[0].arn
  priority     = 10

  action {
    type             = "forward"
    target_group_arn = aws_lb_target_group.api_target_group.arn
  }

  condition {
    http_header {
      http_header_name = "X-Origin-Verify"
      values           = [var.origin_verify_value]
    }
  }
}