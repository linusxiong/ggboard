package hostport

import (
	"net"
	"net/http"
)

func from(req *http.Request, ip, port string) string {
	req.RemoteAddr = ip + ":40000"    // want hostport
	req.RemoteAddr = ip + ":" + port  // want hostport
	addr := "[" + ip + "]" + ":40000" // want hostport

	req.RemoteAddr = net.JoinHostPort(ip, port)
	req.RemoteAddr = "192.0.2.1" + ":40000"
	key := ip + ":" + port
	return addr + key
}
