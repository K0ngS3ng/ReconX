pipeline {
  agent any
  environment {
    GO111MODULE = 'on'
  }
  stages {
    stage('Checkout') {
      steps { checkout scm }
    }
      stage('Go: Setup') {
        steps {
          sh '''
          echo "Checking Go installation..."

          if command -v go >/dev/null 2>&1; then
              echo "Go is already installed: $(go version)"
          else
              echo "Go not found. Installing Go..."
              wget -q https://go.dev/dl/go1.23.2.linux-amd64.tar.gz
              sudo tar -C /usr/local -xzf go1.23.2.linux-amd64.tar.gz

              # Add Go to PATH for future steps
              export PATH=$PATH:/usr/local/go/bin

              echo "Go installed: $(/usr/local/go/bin/go version)"
          fi
          '''
        }
      }
    stage('Go: Tidy & Build') {
      steps {
        sh 'go version'
        sh 'go mod tidy'
        sh 'go build ./...'
      }
    }
    stage('Go: Test') {
      steps {
        sh 'go test ./...'
      }
    }
    stage('Dashboard: Build') {
      steps {
        dir('dashboard/frontend') {
          sh 'if [ -f package-lock.json ] || [ -f yarn.lock ]; then true; fi'
          sh 'npm ci || npm install'
          sh 'npm run build || true'
        }
      }
    }
    stage('Archive artifacts') {
      steps {
        archiveArtifacts artifacts: 'config/**, README.md', fingerprint: true
      }
    }
  }
  post {
    always {
      echo 'Pipeline finished'
    }
  }
}
