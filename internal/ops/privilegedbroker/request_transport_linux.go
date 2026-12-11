//go:build linux

package privilegedbroker

import (
	"github.com/AviaryDevs/solovey-platform/brokerframe"
	"net"

	"github.com/AviaryDevs/solovey-platform/brokertransport"
)

func preparePeerListener(listener *net.UnixListener) error {
	return brokertransport.PrepareListener(listener)
}

func preparePeerConnection(connection *net.UnixConn) error {
	return brokertransport.PrepareConnection(connection)
}

func readPeerRequest(connection *net.UnixConn, target *Request, limit int) (WriterCredentials, error) {
	var decode func([]byte) error
	if target != nil {
		decode = func(body []byte) error { return brokerframe.DecodeStrict(body, target) }
	}
	writer, err := brokertransport.ReadFrame(connection, limit, decode)
	return WriterCredentials(writer), err
}
