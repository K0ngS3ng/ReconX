pipeline {
  agent any
  environment {
    GO111MODULE = 'on'
  }
  stages {
    stage('Checkout') {
      steps { checkout scm }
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
