pipeline {
    agent {
        kubernetes {
            inheritFrom 'docker-nuc'
            defaultContainer 'golang'
        }
    }

    options {
        timeout(time: 30, unit: 'MINUTES')
        disableConcurrentBuilds()
        buildDiscarder(logRotator(numToKeepStr: '20'))
    }

    environment {
        IMAGE     = 'docker.io/rhoulihan/glidepath'
        PLATFORMS = 'linux/amd64,linux/arm64'
        KUBECTL   = 'registry.k8s.io/kubectl:v1.32.13@sha256:fbfd671cd51f0be98174170f2000cbb97d2788e2270bc1697323d401558307e1'
        SITE      = 'https://glidepath.houli.eu'
    }

    stages {
        stage('Test') {
            steps {
                sh 'make check'
            }
        }

        stage('Build and push') {
            when { branch 'main' }
            steps {
                script {
                    env.TAG = env.GIT_COMMIT.take(7)
                }
                container('docker') {
                    sh "timeout 120 sh -c 'until docker info >/dev/null 2>&1; do sleep 2; done'"
                    withCredentials([usernamePassword(
                        credentialsId: 'dockerhub',
                        usernameVariable: 'DH_USER',
                        passwordVariable: 'DH_TOKEN'
                    )]) {
                        sh 'echo "$DH_TOKEN" | docker login -u "$DH_USER" --password-stdin'
                    }
                    sh 'docker buildx create --name glidepath --driver docker-container --use'
                    sh 'docker buildx build --platform "$PLATFORMS" --build-arg VERSION="$TAG" -t "$IMAGE:$TAG" --push .'
                }
            }
        }

        stage('Deploy') {
            when { branch 'main' }
            steps {
                container('docker') {
                    withCredentials([file(credentialsId: 'glidepath-kubeconfig', variable: 'KUBECONFIG_FILE')]) {
                        sh '''
                            kubectl() {
                                docker run --rm -v "$KUBECONFIG_FILE:/kubeconfig:ro" -e KUBECONFIG=/kubeconfig "$KUBECTL" "$@"
                            }
                            kubectl -n glidepath set image deployment/glidepath glidepath="$IMAGE:$TAG"
                            kubectl -n glidepath rollout status deployment/glidepath --timeout=120s
                        '''
                    }
                }
            }
        }

        stage('Smoke test') {
            when { branch 'main' }
            steps {
                sh '''
                    curl -fsS --retry 5 --retry-delay 5 --retry-all-errors "$SITE/healthz"
                    for i in 1 2 3 4 5 6; do
                        if curl -fsS "$SITE/" | grep -q "$TAG"; then
                            echo "The live page shows version $TAG"
                            exit 0
                        fi
                        sleep 5
                    done
                    echo "The live page does not show version $TAG" >&2
                    exit 1
                '''
            }
        }
    }

    post {
        always {
            container('docker') {
                sh 'docker logout || true'
            }
        }
    }
}
