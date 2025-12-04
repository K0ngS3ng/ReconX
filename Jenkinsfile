pipeline {
  agent any
  environment {
    GO111MODULE = 'on'
    GOROOT = "${HOME}/.local/go"
    GOPATH = "${HOME}/go"
    PATH = "${GOPATH}/bin:${GOROOT}/bin:${PATH}"
  }
  stages {
    stage('Checkout') {
      steps { checkout scm }
    }

    stage('Go: Setup') {
      steps {
        sh '''
        echo "Checking Golang installation..."

        if command -v go >/dev/null 2>&1; then
            echo "Go already installed: $(go version)"
        else
            echo "Installing Golang (latest)..."

            GO_VERSION=1.23.3
            INSTALL_DIR=$HOME/.local
            mkdir -p $INSTALL_DIR

            wget -q https://go.dev/dl/go${GO_VERSION}.linux-amd64.tar.gz -O /tmp/go.tar.gz

            # Extract into ~/.local without sudo
            tar -C $INSTALL_DIR -xzf /tmp/go.tar.gz

            # Set environment variables for Jenkins pipeline
            export GOROOT=$INSTALL_DIR/go
            export GOPATH=$HOME/go
            export PATH=$GOPATH/bin:$GOROOT/bin:$PATH

            echo "export GOROOT=$INSTALL_DIR/go" >> ~/.bash_profile
            echo "export GOPATH=$HOME/go" >> ~/.bash_profile
            echo "export PATH=$GOPATH/bin:$GOROOT/bin:$PATH" >> ~/.bash_profile

            echo "Go installed: $($INSTALL_DIR/go/bin/go version)"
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
          // Use npm ci for reproducible installs
          sh 'npm ci'
          sh 'npm run build'
        }
      }
    }
  }
  post {
    always {
      echo 'Pipeline finished'
    }
  }
}
