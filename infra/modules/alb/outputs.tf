output "alb_arn" {
  value = aws_lb.app_alb.arn
}

output "alb_arn_suffix" {
  value = aws_lb.app_alb.arn_suffix
}

output "alb_dns_name" {
  value = aws_lb.app_alb.dns_name
}

output "alb_zone_id" {
  value = aws_lb.app_alb.zone_id
}

output "target_group_arn" {
  value = aws_lb_target_group.api_target_group.arn
}

output "target_group_arn_suffix" {
  value = aws_lb_target_group.api_target_group.arn_suffix
}

output "security_group_id" {
  value = aws_security_group.alb_security_group.id
}