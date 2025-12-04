package main

import (
    "log"
    "time"

    "github.com/yourname/reconx/internal/worker"
)

func main() {
    log.Println("starting worker (dev)")
    go worker.RunAgent()

    // keep running
    for {
        time.Sleep(10 * time.Second)
    }
}
package main

import (
    "log"
    "time"
    "github.com/yourname/reconx/internal/worker"
)

func main() {
    log.Println("starting worker (dev)")
    go worker.RunAgent()

    // keep running
    for {
        time.Sleep(10 * time.Second)
    }
}
package worker
package main

import (
    "log"
    "time"
    "github.com/yourname/reconx/internal/worker"
)

func main() {
    log.Println("starting worker (dev)")
    go worker.RunAgent()

    // keep running
    for {
        time.Sleep(10 * time.Second)
    }
}
