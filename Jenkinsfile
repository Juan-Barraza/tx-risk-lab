pipeline {
    agent any

    options {
        disableConcurrentBuilds(abortPrevious: true)
        timeout(time: 12, unit: 'MINUTES')
        timestamps()
        buildDiscarder(logRotator(numToKeepStr: '20', artifactNumToKeepStr: '5'))
    }

    parameters {
        booleanParam(
            name: 'ENABLE_SONARQUBE',
            defaultValue: false,
            description: 'Ejecutar analisis estatico en SonarQube (requiere contenedor activo y credencial sonarqube-token)'
        )
        booleanParam(
            name: 'FORCE_BUILD',
            defaultValue: false,
            description: 'Ignorar filtro git diff y ejecutar tests/build aunque solo hayan cambiado archivos en infra/ o docs'
        )
        booleanParam(
            name: 'DEPLOY_TO_STAGING',
            defaultValue: true,
            description: 'En rama staging: desplegar automaticamente en ECS Staging'
        )
        booleanParam(
            name: 'DEPLOY_TO_PROD',
            defaultValue: false,
            description: 'SOLO EN RAMA MAIN (manual): promover y desplegar la imagen validada en ECS Production'
        )
        string(
            name: 'PROMOTE_IMAGE_TAG',
            defaultValue: '',
            description: 'Opcional (con DEPLOY_TO_PROD=true): SHA exacto ya existente en ECR para promover sin reconstruir'
        )
    }

    environment {
        // Constantes puras de build (los nombres de AWS vienen inyectados en /opt/cicd/jenkins.env)
        SONAR_HOST_URL  = 'http://sonarqube:9000'
        GOMODCACHE      = '/var/jenkins_home/.cache/go-mod'
        GOCACHE         = '/var/jenkins_home/.cache/go-build'
        DOCKER_BUILDKIT = '1'
    }

    stages {
        stage('1. Preflight & Change Detection') {
            steps {
                script {
                    // 1. Validar herramientas y variables inyectadas desde Terraform
                    sh '''
                        set -euo pipefail
                        for cmd in git go docker aws jq; do
                          command -v "$cmd" >/dev/null 2>&1 || { echo "ERROR: falta $cmd en el agente"; exit 1; }
                        done

                        for var in AWS_REGION ECR_REPOSITORY ECS_CONTAINER_NAME ECS_STAGING_CLUSTER ECS_STAGING_SERVICE ECS_STAGING_TASK_FAMILY; do
                          if [ -z "$(printenv "$var" 2>/dev/null || true)" ]; then
                            echo "ERROR: variable de entorno requerida no configurada en Jenkins: $var"
                            exit 1
                          fi
                        done

                        mkdir -p "${GOMODCACHE}" "${GOCACHE}"
                    '''

                    // 2. Resolver cuenta AWS e imagen destino via IAM Instance Profile
                    def gitSha = sh(script: 'git rev-parse --short=7 HEAD', returnStdout: true).trim()
                    def customTag = (params.PROMOTE_IMAGE_TAG ?: '').trim()
                    env.IMAGE_TAG = (env.BRANCH_NAME == 'main' && params.DEPLOY_TO_PROD && customTag) ? customTag : gitSha

                    env.AWS_ACCOUNT_ID = sh(
                        script: 'aws sts get-caller-identity --query Account --output text',
                        returnStdout: true
                    ).trim()
                    env.ECR_REGISTRY = "${env.AWS_ACCOUNT_ID}.dkr.ecr.${env.AWS_REGION}.amazonaws.com"
                    env.ECR_IMAGE    = "${env.ECR_REGISTRY}/${env.ECR_REPOSITORY}"

                    // 3. Verificar si la imagen inmutable ya existe en ECR (Build Once, Promote Anywhere)
                    def imageExists = sh(
                        script: """
                            aws ecr describe-images \
                              --region "${env.AWS_REGION}" \
                              --repository-name "${env.ECR_REPOSITORY}" \
                              --image-ids imageTag="${env.IMAGE_TAG}" >/dev/null 2>&1
                        """,
                        returnStatus: true
                    ) == 0
                    env.IMAGE_IN_ECR = imageExists ? 'true' : 'false'

                    // Si se especifico un PROMOTE_IMAGE_TAG manual en main, DEBE existir ya en ECR
                    if (env.BRANCH_NAME == 'main' && params.DEPLOY_TO_PROD && customTag) {
                        if (!imageExists) {
                            error("La imagen ${env.ECR_IMAGE}:${customTag} no existe en ECR. No se puede promover.")
                        }
                        env.SHOULD_BUILD_APP = 'false'
                        echo "Promocion directa de imagen inmutable verificada en ECR: ${env.ECR_IMAGE}:${env.IMAGE_TAG}"
                        return
                    }

                    // Si en main (fast-forward desde staging) la imagen del commit exacto ya existe en ECR y no se fuerza rebuild
                    if (env.BRANCH_NAME == 'main' && imageExists && !params.FORCE_BUILD) {
                        env.SHOULD_BUILD_APP = 'false'
                        echo "Imagen ${env.ECR_IMAGE}:${env.IMAGE_TAG} ya existe en ECR (validada en staging). Se omite rebuild."
                        return
                    }

                    if (params.FORCE_BUILD) {
                        env.SHOULD_BUILD_APP = 'true'
                        echo "FORCE_BUILD=true -> se ejecutara el pipeline de compilacion completo."
                        return
                    }

                    // 4. Filtro git diff para no compilar si solo cambiaron archivos en infra/ o docs
                    def changedFiles = ''
                    if (env.CHANGE_ID) {
                        def targetBranch = env.CHANGE_TARGET ?: 'staging'
                        sh "git fetch --no-tags origin ${targetBranch}"
                        changedFiles = sh(
                            script: "git diff --name-only origin/${targetBranch}...HEAD",
                            returnStdout: true
                        ).trim()
                    } else {
                        def hasParent = sh(script: 'git rev-parse --verify HEAD~1 >/dev/null 2>&1', returnStatus: true) == 0
                        if (!hasParent) {
                            env.SHOULD_BUILD_APP = 'true'
                            return
                        }
                        changedFiles = sh(script: 'git diff --name-only HEAD~1..HEAD', returnStdout: true).trim()
                    }

                    echo "Archivos modificados:\n${changedFiles ?: '(ninguno)'}"

                    def appPattern = ~/^(cmd\/|internal\/|migrations\/|go\.mod$|go\.sum$|(?:infra\/)?Dockerfile$|\.dockerignore$|Jenkinsfile$|sonar-project\.properties$)/
                    def touchesApp = changedFiles.split('\n').any { file -> file ==~ appPattern }

                    env.SHOULD_BUILD_APP = touchesApp ? 'true' : 'false'
                    if (!touchesApp) {
                        echo "Sin cambios en codigo Go/Docker. Se omiten tests, build y push."
                    }
                }
            }
        }

        stage('2. Vet, Unit Tests & Compile Check') {
            when {
                expression { env.SHOULD_BUILD_APP == 'true' }
            }
            steps {
                sh '''
                    set -euo pipefail
                    go vet ./...
                    go test -race -count=1 -coverprofile=coverage.out ./internal/...
                    go build -o /dev/null ./cmd/api
                '''
            }
        }

        stage('3. SonarQube Analysis (Optional)') {
            when {
                allOf {
                    expression { env.SHOULD_BUILD_APP == 'true' }
                    expression { params.ENABLE_SONARQUBE }
                }
            }
            steps {
                withCredentials([string(credentialsId: 'sonarqube-token', variable: 'SONAR_TOKEN')]) {
                    sh '''
                        set -euo pipefail
                        if command -v sonar-scanner >/dev/null 2>&1; then
                          sonar-scanner \
                            -Dsonar.host.url="${SONAR_HOST_URL}" \
                            -Dsonar.token="${SONAR_TOKEN}"
                        else
                          COMPOSE_NET=$(docker inspect -f '{{range $k,$v := .NetworkSettings.Networks}}{{$k}}{{end}}' cicd-jenkins | awk '{print $1}')
                          docker run --rm \
                            --network "${COMPOSE_NET}" \
                            --volumes-from cicd-jenkins \
                            -w "${WORKSPACE}" \
                            -e SONAR_HOST_URL="${SONAR_HOST_URL}" \
                            -e SONAR_TOKEN="${SONAR_TOKEN}" \
                            sonarsource/sonar-scanner-cli:latest
                        fi
                    '''
                }
            }
        }

        stage('4. Docker Build (BuildKit)') {
            when {
                expression { env.SHOULD_BUILD_APP == 'true' }
            }
            steps {
                sh '''
                    set -euo pipefail
                    docker build \
                      -f infra/Dockerfile \
                      --tag "${ECR_IMAGE}:${IMAGE_TAG}" \
                      --label "org.opencontainers.image.revision=${IMAGE_TAG}" \
                      .
                '''
            }
        }

        stage('5. Push Immutable Image to ECR') {
            when {
                allOf {
                    anyOf {
                        branch 'staging'
                        branch 'main'
                    }
                    expression { env.SHOULD_BUILD_APP == 'true' }
                }
            }
            steps {
                sh '''
                    set -euo pipefail
                    aws ecr get-login-password --region "${AWS_REGION}" \
                      | docker login --username AWS --password-stdin "${ECR_REGISTRY}"
                    docker push "${ECR_IMAGE}:${IMAGE_TAG}"
                '''
                script {
                    env.IMAGE_IN_ECR = 'true'
                }
            }
        }

        stage('6. Auto Deploy to ECS Staging') {
            when {
                allOf {
                    branch 'staging'
                    expression { env.SHOULD_BUILD_APP == 'true' }
                    expression { params.DEPLOY_TO_STAGING != false }
                }
            }
            steps {
                script {
                    deployToEcs(
                        env.ECS_STAGING_CLUSTER,
                        env.ECS_STAGING_SERVICE,
                        env.ECS_STAGING_TASK_FAMILY,
                        "${env.ECR_IMAGE}:${env.IMAGE_TAG}",
                        env.ECS_CONTAINER_NAME
                    )
                }
            }
        }

        stage('7. Manual Deploy to ECS Production') {
            when {
                allOf {
                    branch 'main'
                    expression { params.DEPLOY_TO_PROD }
                }
            }
            steps {
                script {
                    if (!env.ECS_PROD_CLUSTER || !env.ECS_PROD_SERVICE || !env.ECS_PROD_TASK_FAMILY) {
                        error('Las variables ECS_PROD_* no estan configuradas aun en /opt/cicd/jenkins.env.')
                    }
                    if (env.IMAGE_IN_ECR != 'true') {
                        error("La imagen ${env.ECR_IMAGE}:${env.IMAGE_TAG} no esta disponible en ECR. Ejecuta primero con FORCE_BUILD=true o pasa un PROMOTE_IMAGE_TAG valido.")
                    }

                    deployToEcs(
                        env.ECS_PROD_CLUSTER,
                        env.ECS_PROD_SERVICE,
                        env.ECS_PROD_TASK_FAMILY,
                        "${env.ECR_IMAGE}:${env.IMAGE_TAG}",
                        env.ECS_CONTAINER_NAME
                    )
                }
            }
        }
    }

    post {
        success {
            script {
                if (env.BRANCH_NAME == 'main' && !params.DEPLOY_TO_PROD) {
                    echo "Build en main completado. Imagen ${env.ECR_IMAGE}:${env.IMAGE_TAG} lista para promocion manual (ejecuta Build with Parameters -> DEPLOY_TO_PROD=true)."
                }
            }
        }
        always {
            sh '''
                rm -f coverage.out current-taskdef.json new-taskdef.json
                if [ -n "${ECR_IMAGE:-}" ] && [ -n "${IMAGE_TAG:-}" ]; then
                  docker rmi "${ECR_IMAGE}:${IMAGE_TAG}" >/dev/null 2>&1 || true
                fi
                docker image prune -f --filter "until=72h" >/dev/null 2>&1 || true
            '''
        }
    }
}

def deployToEcs(String cluster, String service, String taskFamily, String imageUri, String containerName) {
    withEnv([
        "TARGET_CLUSTER=${cluster}",
        "TARGET_SERVICE=${service}",
        "TARGET_TASK_FAMILY=${taskFamily}",
        "TARGET_IMAGE=${imageUri}",
        "TARGET_CONTAINER=${containerName}"
    ]) {
        sh '''
            set -euo pipefail
            echo "Desplegando ${TARGET_IMAGE} en cluster=${TARGET_CLUSTER} service=${TARGET_SERVICE}..."

            aws ecs describe-task-definition \
              --region "${AWS_REGION}" \
              --task-definition "${TARGET_TASK_FAMILY}" \
              --query 'taskDefinition' > current-taskdef.json

            jq --arg IMAGE "${TARGET_IMAGE}" \
               --arg CONTAINER "${TARGET_CONTAINER}" \
               'del(.taskDefinitionArn, .revision, .status, .requiresAttributes, .compatibilities, .registeredAt, .registeredBy, .deregisteredAt)
                | .containerDefinitions |= map(if .name == $CONTAINER then .image = $IMAGE else . end)' \
               current-taskdef.json > new-taskdef.json

            NEW_TD_ARN=$(aws ecs register-task-definition \
              --region "${AWS_REGION}" \
              --cli-input-json file://new-taskdef.json \
              --query 'taskDefinition.taskDefinitionArn' \
              --output text)

            echo "Nueva Task Definition registrada: ${NEW_TD_ARN}"

            aws ecs update-service \
              --region "${AWS_REGION}" \
              --cluster "${TARGET_CLUSTER}" \
              --service "${TARGET_SERVICE}" \
              --task-definition "${NEW_TD_ARN}" \
              --query 'service.deployments[0].{status:status,taskDefinition:taskDefinition,desired:desiredCount}'

            echo "Esperando estabilizacion del servicio ECS (health check + circuit breaker)..."
            aws ecs wait services-stable \
              --region "${AWS_REGION}" \
              --cluster "${TARGET_CLUSTER}" \
              --services "${TARGET_SERVICE}"
        '''
    }
}