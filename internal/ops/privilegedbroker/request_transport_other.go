//go:build !linux

package privilegedbroker

import "net"

func readPeerRequest(connection *net.UnixConn, target *Request, limit int) (WriterCredentials, error) {
	return WriterCredentials{}, ReadFrame(connection, target, limit)
}
