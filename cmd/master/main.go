package main

import (
    "log"

    "github.com/yourname/reconx/internal/master"
)

func main() {
    r := master.NewServer()

    log.Println("starting master server on :8080")
    if err := r.Run(":8080"); err != nil {
        log.Fatalf("server exited: %v", err)
    }
}
package main

package main

import (
    "log"

    "github.com/yourname/reconx/internal/master"
)

func main() {
    r := master.NewServer()

    log.Println("starting master server on :8080")
    if err := r.Run(":8080"); err != nil {
        log.Fatalf("server exited: %v", err)
    }
}
