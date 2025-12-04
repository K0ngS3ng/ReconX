package dashboard

import (
    "html/template"
    "net/http"
    "sync"

    "github.com/gin-gonic/gin"
    "github.com/gorilla/websocket"
)

var upgrader = websocket.Upgrader{
    CheckOrigin: func(r *http.Request) bool { return true },
}

type Hub struct {
    mu      sync.Mutex
    clients map[*websocket.Conn]struct{}
}

func NewHub() *Hub {
    return &Hub{clients: make(map[*websocket.Conn]struct{})}
}

func (h *Hub) Broadcast(message []byte) {
    h.mu.Lock()
    defer h.mu.Unlock()
    for c := range h.clients {
        _ = c.WriteMessage(websocket.TextMessage, message)
    }
}

func (h *Hub) Add(c *websocket.Conn) {
    h.mu.Lock()
    h.clients[c] = struct{}{}
    h.mu.Unlock()
}

func (h *Hub) Remove(c *websocket.Conn) {
    h.mu.Lock()
    delete(h.clients, c)
    h.mu.Unlock()
}

// RegisterRoutes mounts dashboard UI and websocket endpoints onto the router.
func RegisterRoutes(r *gin.Engine) {
    tmpl := template.Must(template.ParseFiles("dashboard/frontend/index.html"))
    hub := NewHub()

    r.GET("/ui", func(c *gin.Context) {
        c.Header("Content-Type", "text/html; charset=utf-8")
        tmpl.Execute(c.Writer, nil)
    })

    r.GET("/ws", func(c *gin.Context) {
        conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
        if err != nil {
            return
        }
        hub.Add(conn)
        defer func() {
            hub.Remove(conn)
            conn.Close()
        }()

        // Send a welcome message and echo any received messages back.
        conn.WriteMessage(websocket.TextMessage, []byte("welcome"))
        for {
            _, msg, err := conn.ReadMessage()
            if err != nil {
                break
            }
            // echo back
            hub.Broadcast(msg)
        }
    })
}
