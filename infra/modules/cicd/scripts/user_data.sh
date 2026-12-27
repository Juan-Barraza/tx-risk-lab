#!/bin/bash
set -euxo pipefail

if [ ! -f /swapfile ]; then
  fallocate -l 4G /swapfile
  chmod 600 /swapfile
  mkswap /swapfile
  swapon /swapfile
  echo '/swapfile none swap sw 0 0' >> /etc/fstab
fi

echo 'vm.max_map_count=262144' > /etc/sysctl.d/99-sonarqube.conf
sysctl --system

dnf install -y docker git
systemctl enable --now docker
usermod -aG docker ec2-user

mkdir -p /usr/local/lib/docker/cli-plugins
curl -fsSL "https://github.com/docker/compose/releases/latest/download/docker-compose-linux-$(uname -m)" \
  -o /usr/local/lib/docker/cli-plugins/docker-compose
chmod +x /usr/local/lib/docker/cli-plugins/docker-compose

mkdir -p /opt/cicd
SONAR_DB_PASS=$(openssl rand -hex 16)
DOCKER_GID=$(stat -c '%g' /var/run/docker.sock)

# Variables para Docker Compose (puertos, GID de docker y password interno de Sonar DB)
cat <<EOF > /opt/cicd/.env
DOCKER_GID=$${DOCKER_GID}
JENKINS_PORT=${jenkins_port}
SONARQUBE_PORT=${sonarqube_port}
SONAR_DB_PASSWORD=$${SONAR_DB_PASS}
EOF
chmod 600 /opt/cicd/.env

# Variables exclusivas para los pipelines dentro del contenedor Jenkins
cat <<'EOF' > /opt/cicd/jenkins.env
AWS_REGION=${aws_region}
ECR_REPOSITORY=${ecr_repository_name}
ECS_CONTAINER_NAME=${ecs_container_name}
ECS_STAGING_CLUSTER=${ecs_staging_cluster_name}
ECS_STAGING_SERVICE=${ecs_staging_service_name}
ECS_STAGING_TASK_FAMILY=${ecs_staging_task_family}
ECS_PROD_CLUSTER=${ecs_prod_cluster_name}
ECS_PROD_SERVICE=${ecs_prod_service_name}
ECS_PROD_TASK_FAMILY=${ecs_prod_task_family}
EOF
chmod 600 /opt/cicd/jenkins.env

%{ if enable_sonarqube }
cat <<'COMPOSE' > /opt/cicd/docker-compose.yml
services:
  jenkins:
    image: ${jenkins_image}
    container_name: cicd-jenkins
    restart: unless-stopped
    env_file:
      - /opt/cicd/jenkins.env
    group_add:
      - "$${DOCKER_GID}"
    ports:
      - "$${JENKINS_PORT}:8080"
    volumes:
      - jenkins_home:/var/jenkins_home
      - /var/run/docker.sock:/var/run/docker.sock

  sonar-db:
    image: postgres:16-alpine
    container_name: cicd-sonar-db
    restart: unless-stopped
    environment:
      POSTGRES_USER: sonar
      POSTGRES_PASSWORD: $${SONAR_DB_PASSWORD}
      POSTGRES_DB: sonar
    volumes:
      - sonar_db_data:/var/lib/postgresql/data
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -U sonar -d sonar"]
      interval: 10s
      timeout: 5s
      retries: 5

  sonarqube:
    image: sonarqube:lts-community
    container_name: cicd-sonarqube
    restart: unless-stopped
    depends_on:
      sonar-db:
        condition: service_healthy
    environment:
      SONAR_JDBC_URL: jdbc:postgresql://sonar-db:5432/sonar
      SONAR_JDBC_USERNAME: sonar
      SONAR_JDBC_PASSWORD: $${SONAR_DB_PASSWORD}
    ports:
      - "127.0.0.1:$${SONARQUBE_PORT}:9000"
    volumes:
      - sonar_data:/opt/sonarqube/data
      - sonar_extensions:/opt/sonarqube/extensions
      - sonar_logs:/opt/sonarqube/logs

volumes:
  jenkins_home:
  sonar_db_data:
  sonar_data:
  sonar_extensions:
  sonar_logs:
COMPOSE
%{ else }
cat <<'COMPOSE' > /opt/cicd/docker-compose.yml
services:
  jenkins:
    image: ${jenkins_image}
    container_name: cicd-jenkins
    restart: unless-stopped
    env_file:
      - /opt/cicd/jenkins.env
    group_add:
      - "$${DOCKER_GID}"
    ports:
      - "$${JENKINS_PORT}:8080"
    volumes:
      - jenkins_home:/var/jenkins_home
      - /var/run/docker.sock:/var/run/docker.sock

volumes:
  jenkins_home:
COMPOSE
%{ endif }

cd /opt/cicd && docker compose up -d