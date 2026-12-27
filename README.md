# tx-risk-lab — Transaction Risk API & Production-Grade AWS Architecture

A backend architecture and Infrastructure as Code (**IaC**) laboratory built with **Go** and **Terraform** to operate a resilient transaction risk evaluation API on **AWS**.

Beyond serving as a testing sandbox, this repository is structured as a **production-viable blueprint for real `staging` and `production` environments**: it enforces private network isolation, immutable container delivery, the *Transactional Outbox* pattern over Amazon SQS, SLA-driven observability, and a CI/CD pipeline with zero static AWS keys and zero publicly exposed administrative ports.

---

## 1. Purpose & Production Viability

The main goal of `tx-risk-lab` is to demonstrate — and validate under load — how to architect a modern financial/transactional backend while avoiding common cloud prototype anti-patterns:

- **From lab to production without rewriting infrastructure:** Both `staging` and `production` consume the exact same **11 Terraform modules**. Moving from a cost-controlled lab to a highly available production deployment is handled strictly through variables (Multi-AZ, replication, end-to-end TLS, FIFO queues, and extended alarms).
- **Resilience by design:** The critical transaction evaluation path is decoupled from event publishing via **Transactional Outbox + Circuit Breaker**, paired with explicit graceful degradation policies (`fail-open` for rate limiting and `degrade_review` for velocity checks if cache becomes unavailable).
- **Security without operational friction:** Neither the database, Redis, Fargate tasks, nor the CI/CD server has a public IP or open SSH port. All administrative access runs through **AWS Systems Manager (SSM)** and least-privilege IAM roles.

---

## 2. AWS Architecture

```mermaid
flowchart LR
    Client([Client / k6]) -->|HTTPS| CF[Amazon CloudFront]
    CF -->|Prefix List Only| ALB[Application Load Balancer]
    ALB --> ECS[ECS Fargate<br/>Go Risk API]

    ECS -->|TLS / Secrets Manager| RDS[(RDS PostgreSQL 16)]
    ECS -->|Velocity & Rate Limit| Redis[(ElastiCache Redis 7)]
    ECS -->|Outbox Worker<br/>sqs:SendMessage| SQS[[Amazon SQS<br/>Standard / FIFO]]
    SQS -->|Max Receive Count| DLQ[[SQS Dead-Letter Queue]]

    ECS -->|Logs + Metrics| CW[CloudWatch<br/>Dashboard & Alarms]
    CW --> SNS[SNS Email Alerts]

    GH([GitHub Webhooks]) -->|HTTPS HMAC| APIGW[API Gateway + Lambda Proxy]
    APIGW -->|Private VPC| CICD[Private CI/CD EC2<br/>Jenkins + SonarQube]
    Dev([Operator]) -.->|SSM Session Manager| CICD
    CICD -->|IAM Instance Profile| ECR[(Amazon ECR)]
    CICD -->|Register TD & Update Service| ECS
```

### Traffic & Event Flow

1. **Edge Layer:** All external traffic enters through **CloudFront**. The **ALB** Security Group restricts inbound traffic exclusively to the CloudFront *Managed Prefix List*, blocking direct hits to the load balancer DNS.
2. **Compute (ECS Fargate):** Go API tasks run in private subnets with combined autoscaling (**average CPU** + **ALB Request Count Per Target**) and the **Deployment Circuit Breaker** enabled for automatic rollback if `/health/ready` fails.
3. **Persistence & Low-Latency State:**
   - **RDS PostgreSQL 16** stores transactions and the `outbox` table inside the same ACID transaction.
   - **ElastiCache Redis 7** enforces sliding-window velocity checks and request rate limiting.
4. **Asynchronous Event Publishing (Outbox → SQS):** A background worker polls pending batches from PostgreSQL and publishes them to **Amazon SQS** (with configurable fallback to `webhook` or `log`). On repeated failures, a **Circuit Breaker** pauses delivery and applies exponential backoff to protect the system. Messages that downstream consumers fail to process after `max_receive_count` attempts are routed to the **DLQ**.

---

## 3. Engineering Patterns Implemented

| Area | Pattern / Mechanism | Production Purpose |
| :--- | :--- | :--- |
| **Event Consistency** | Transactional Outbox (`internal/outbox`) | Guarantees *at-least-once* delivery without losing events if SQS experiences transient failures after committing a transaction in PostgreSQL. |
| **Fault Protection** | Circuit Breaker + Exponential Backoff | Prevents network, log, and connection saturation when an external endpoint or queue degrades. |
| **Cache Fault Tolerance** | `velocity_failure_policy=degrade_review` & `rate_limit_fail_open=true` | Prevents a Redis outage from halting traffic or blindly approving transactions by routing velocity checks to manual review. |
| **Adaptive Messaging** | `SQSPublisher` with Standard & FIFO support | Uses a **Standard** queue in `staging` (unconstrained throughput for `k6` load testing) and a **high-throughput FIFO** queue (`perMessageGroupId`) in `production` to guarantee ordering per `TenantID` and deduplication per `EventID`. |
| **Artifact Immutability** | *Build Once, Promote Anywhere* (`<git-sha>`) | The exact Docker image built and verified in `staging` is promoted by immutable SHA tag to `production` without rebuilding. |
| **Secrets & Configuration** | Secrets Manager + SSM Parameter Store | Database and Redis credentials are injected at runtime from Secrets Manager; operational settings come from SSM/environment variables with no secrets in source control. |

---

## 4. Environment Parity: `staging` vs `production`

The same Terraform codebase scales from a cost-conscious staging lab to a production-grade HA setup solely through `terraform.tfvars`:

| Capability | `staging` (Lab / Pre-prod) | `production` (Real HA Workload) |
| :--- | :--- | :--- |
| **Networking (VPC)** | Multi-AZ (public & private subnets) | Multi-AZ with redundant NAT Gateways (`single_nat_gateway = false`) |
| **Edge (CloudFront + ALB)** | Default CloudFront domain, no Deletion Protection | Custom domain + Route 53 + ACM certificate + Deletion Protection |
| **RDS PostgreSQL 16** | `db.t4g.micro`, Single-AZ, SSL `require` | Production-sized instance, **Multi-AZ**, automated backups & extended retention |
| **ElastiCache Redis 7** | `cache.t4g.micro`, 1 node, optional TLS | Multi-node replication group + **in-transit TLS + Auth Token** in Secrets Manager |
| **ECS Fargate** | `256 CPU / 512 MB`, `min=1 / max=4`, ECS Exec enabled | Higher baseline capacity, `min >= 2` across AZs, Container Insights enabled |
| **Amazon SQS (Outbox)** | **Standard** queue (4-day retention) + DLQ (14-day) + TLS enforced | **FIFO** queue (`perMessageGroupId`, 14-day retention) + DLQ + TLS enforced |
| **Observability** | Unified Dashboard + **7 Core Alarms** (Free Tier friendly) | Dashboard + 7 Core Alarms + **5 Extended Alarms** (ECS memory, RDS storage, Redis CPU, circuit open, SQS message age) |
| **CI/CD Deployment** | Automatic on merge to `staging` | **Controlled manual promotion** from `main` (`DEPLOY_TO_PROD=true`) |

---

## 5. CI/CD Strategy (Private Jenkins + SonarQube)

The CI/CD control plane runs on a private EC2 instance (`t3.medium`, 40 GB EBS, 4 GB swap) provisioned with Terraform and operated with zero static AWS credentials via an **IAM Instance Profile** scoped strictly to ECR and the target ECS services.

### Access & Webhook Architecture
- **Operator access:** Private port-forwarding via **AWS SSM Session Manager** (port `8080` for Jenkins, `9000` for SonarQube). No public `22`, `8080`, or `9000` ports are exposed to the internet.
- **GitHub webhooks:** An **API Gateway + Lambda Proxy** receives HTTPS webhook payloads from GitHub, validates the signature, and forwards trigger events (`push` and `pull_request`) to Jenkins inside the private VPC.
- **Zero hardcoded AWS targets:** Terraform injects AWS resource names (`AWS_REGION`, `ECR_REPOSITORY`, `ECS_*`) into `/opt/cicd/jenkins.env`, cleanly separated from SonarQube database credentials.
- **GitHub API rate limits:** Anonymous access on public repositories is subject to GitHub's 60 req/h quota and Jenkins's API limiter; attaching a GitHub credential is optional for lab runs but recommended for sustained automation or commit status reporting.

### Branch Flow & Pipeline Optimizations

| Event | Executed Stages | Target Duration (Warm Cache) |
| :--- | :--- | :--- |
| **Pull Request (`PR-*`)** | `git diff` → `go vet` → `go test -race` + `coverage.out` → SonarQube *(optional)* → `docker build` (`-f infra/Dockerfile`, BuildKit) | ~1–2 min |
| **Merge to `staging`** | Same as PR + `docker push` immutable `<git-sha>` tag to ECR + auto-deploy to ECS Staging (`wait services-stable`) | ~3.5–5 min |
| **Merge / run on `main`** | Verifies whether `<git-sha>` already exists in ECR (skips rebuild). Deploys to **ECS Production** only on manual trigger (`DEPLOY_TO_PROD=true`) | ~2–3 min (direct promotion) |

**Built-in `Jenkinsfile` optimizations:**
- **`git diff` change detection:** Commits touching only `infra/` or documentation skip Go compilation, Docker builds, and ECS deployments (overridable via `FORCE_BUILD=true`).
- **POSIX shell compatibility:** `sh` blocks avoid Bash-only indirect expansion (`${!var}`), keeping execution portable under `/bin/sh`.
- **Persistent Go caches outside the workspace:** `GOMODCACHE` and `GOCACHE` live under `/var/jenkins_home/.cache/`, preventing repeated module downloads across branches and saving NAT Gateway data transfer.
- **Concurrency & disk hygiene:** `disableConcurrentBuilds(abortPrevious: true)` prevents RAM/swap thrashing on `t3.medium`, while the `post` block prunes dangling images older than 72 hours.
- **Decoupled SonarQube:** Toggleable both at infrastructure level (`cicd_enable_sonarqube`) and per build (`ENABLE_SONARQUBE`), using `--volumes-from cicd-jenkins` on the Compose network to avoid Docker-in-Docker path mismatches.

---

## 6. Observability & Alerting

The `observability` module deploys a unified **CloudWatch Operations Dashboard** covering 5 layers:
1. **ALB:** Total requests, `2xx / 4xx / 5xx` status counts, and `p50 / p95 / p99` response latency.
2. **ECS Fargate:** CPU and memory utilization, *Healthy / Unhealthy* host counts, and structured `slog` log metrics (`ApiErrorLogCount`, `OutboxCircuitOpenCount`).
3. **RDS PostgreSQL:** CPU utilization, active database connections, freeable memory, and free storage space.
4. **ElastiCache Redis:** `EngineCPUUtilization`, memory usage percentage, `CacheHits`, `CacheMisses`, and `Evictions`.
5. **Amazon SQS (Outbox):** Messages sent, deleted, visible (*backlog*), age of the oldest message, and **DLQ** visible messages.

Alerts route through **Amazon SNS** and are split into **7 Core Alarms** (active from `staging`: target 5xx, p95 latency, unhealthy hosts, ECS CPU, RDS CPU/connections, and DLQ messages) plus **5 Extended Alarms** for `production`.

---

## 7. Security Posture

- **Private by default:** RDS, ElastiCache, ECS Fargate, and the CI/CD EC2 instance run in private subnets with no public IPs.
- **Encryption in transit and at rest:** `DenyInsecureTransport` (`aws:SecureTransport=false`) policy and SSE-SQS on SQS queues; SSL `require` on PostgreSQL; TLS + Auth Token support on Redis; HTTPS on CloudFront and API Gateway.
- **Least-privilege IAM:** `ecs_task_role` only allows `sqs:SendMessage` on its exact Outbox queue ARN (plus SSM channels when ECS Exec is enabled); `ecs_execution_role` only reads its explicitly listed secret ARNs.
- **Zero static keys:** Jenkins authenticates to ECR and ECS using its EC2 IAM Instance Profile.

---

## 8. Quick Start

### Local Development
```bash
cp .env.example .env
docker compose up -d
go test -race -count=1 ./internal/...
go run ./cmd/api
```

### Infrastructure Deployment with Terraform (`staging`)
```bash
# 1. Configure environment variables and remote backend
cp infra/environments/staging/terraform.tfvars.example infra/environments/staging/terraform.tfvars

# 2. Initialize, validate, and review the execution plan
terraform -chdir=infra/environments/staging init -backend-config=backend.hcl
terraform -chdir=infra/environments/staging validate
terraform -chdir=infra/environments/staging plan

# 3. Apply infrastructure
terraform -chdir=infra/environments/staging apply
```

*(Bootstrap note: for the initial `staging` rollout, push an initial image to ECR matching `api_image_tag` or trigger the first Jenkins pipeline run so the ECS service can pass `/health/ready` and stabilize.)*

### Teardown (Cost Control)
```bash
terraform -chdir=infra/environments/staging destroy
```
Verify afterward that no residual ECR images, CloudWatch log groups, or orphaned network resources remain in your target region.