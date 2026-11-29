package runtime

import (
	"log/slog"
	"net"
	"strconv"
	"sync"
	"uuid"
)

type PortReservation struct {
	Id   uuid.UUID
	Host string
	Port int
}

type PortManager struct {
	startPort int
	items     []PortReservation
	mu        *sync.Mutex
}

func NewPortManager(startPort int) *PortManager {
	return &PortManager{
		startPort: startPort,
		items:     make([]PortReservation, 0),
		mu:        &sync.Mutex{},
	}
}

func (p *PortManager) ReleaseAll(id uuid.UUID) {
	p.mu.Lock()
	defer p.mu.Unlock()
	newData := make([]PortReservation, 0)
	for _, item := range p.items {
		if item.Id != id {
			newData = append(newData, item)
		}
	}
	p.items = newData
}

func (p *PortManager) ReserveNextAvailablePort(id uuid.UUID, host string) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	port := p.startPort
	for _, ws := range p.items {
		if ws.Host != host {
			continue
		}
		if ws.Port >= port {
			port++
		}
	}
	for isPortBusy(host, strconv.Itoa(port)) {
		port++
	}
	p.items = append(p.items, PortReservation{
		Id:   id,
		Host: host,
		Port: port,
	})
	return port, nil
}

func isPortBusy(host, port string) bool {
	slog.Default().Info("checking port busy", "host", host, "port", port)
	listener, err := net.Listen("tcp", ":"+port)
	if err == nil {
		defer listener.Close()
	}
	return err != nil
}
